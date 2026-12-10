#!/usr/bin/env python3
"""Install or roll back the VSS access overlay on an existing v1.2.0 x86 Compose installation."""
import argparse
import hashlib
import json
import os
import subprocess
import sys
import time
from pathlib import Path

PACKAGE = Path(__file__).resolve().parent
ROOT = "/appfs/cosmo_wander/cwai_data"
ENGINE = ROOT + "/bin/cosmo-engine"
NGINX = ROOT + "/bin/nginx_conf/conf/conf.d/default.conf"
VERSION = "0.1.1"
IMAGE = f"bigview/vss-access:{VERSION}"
SERVICE = "vss-access"
STATE_NAME = ".vss-access-install.json"

def docker(*args, capture=False):
    return subprocess.run(["docker", *map(str, args)], check=True,
                          stdout=subprocess.PIPE if capture else None).stdout

def write(path, data):
    tmp = path.with_suffix(path.suffix + ".new")
    tmp.write_bytes(data)
    tmp.replace(path)

def compose_command(state, overlay=True):
    args = ["compose", "-p", state["project"]]
    for f in state["files"]:
        args.extend(["-f", f])
    if overlay:
        args.extend(["-f", str(PACKAGE / "vss-access.compose.json")])
    return args

def hash_file(path):
    with path.open("rb") as f:
        value = hashlib.sha256()
        for chunk in iter(lambda: f.read(1 << 20), b""):
            value.update(chunk)
        return value.hexdigest()

def verify():
    for line in (PACKAGE / "SHA256SUMS").read_text().splitlines():
        expected, name = line.split("  ", 1)
        if hash_file(PACKAGE / name) != expected:
            raise ValueError("Package checksum mismatch: " + name)

def ready(container, with_bridge):
    # A 200 response from nginx alone cannot establish engine readiness.
    command = """import json,urllib.request
u='http://127.0.0.1:8000/gtw/cwai/System/QueryDeviceInfo'
try:
    r=urllib.request.urlopen(u,timeout=3); j=json.load(r)
    assert 'resCode' in j
except urllib.error.HTTPError as e:
    assert e.code in (401,403)
"""
    if with_bridge:
        command += (
            "assert json.load(urllib.request.urlopen('http://127.0.0.1/vss-access/api/health',timeout=3))"
            f"['version']=={VERSION!r}\n"
        )
    for _ in range(55):
        result = subprocess.run(["docker", "exec", container, "python3", "-c", command],
                                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if result.returncode == 0:
            return
        time.sleep(2)
    raise RuntimeError("Runtime readiness check timed out")

def stopped_bridge(state):
    # Names may vary by Compose version. Address the service using Compose itself.
    ids = docker(*compose_command(state),"ps","-aq",SERVICE,capture=True).decode().split()
    if ids:
        docker(*compose_command(state),"rm","--stop","--force",SERVICE)

def rollback(state):
    stopped_bridge(state)
    docker(*compose_command(state, False),"up","-d","--no-deps","--no-build",
           "--force-recreate",state["service"])
    ready(state["container"],False)

def mount(source,target):
    return {"type":"bind","source":str(source),"target":target,"read_only":True}

def install(container, config):
    verify()
    config = config.resolve(strict=True)
    if config.stat().st_mode & 0o077:
        raise ValueError("Restrict the site configuration with chmod 600 before installation")
    with config.open(encoding="utf8") as f:
        if not json.load(f).get("sites"):
            raise ValueError("Configure at least one VSS site")
    state_file = PACKAGE / STATE_NAME
    if state_file.exists():
        state = json.loads(state_file.read_text())
        if container != state["container"] or str(config) != state["config"]:
            raise ValueError("This installation directory belongs to a different target or configuration")
        docker(*compose_command(state),"up","-d","--no-build",state["service"],SERVICE)
        ready(container,True)
        print("VSS access is active.")
        return
    info = json.loads(docker("inspect",container,capture=True))[0]
    labels = info["Config"]["Labels"]
    project, service = (labels.get("com.docker.compose."+k,"") for k in ("project","service"))
    files = labels.get("com.docker.compose.project.config_files","").split(",")
    if not project or not service or not all(Path(x).is_file() for x in files):
        raise ValueError("Run on the Docker host with the original Compose files available")
    if docker("exec",container,"uname","-m",capture=True).strip()!=b"x86_64":
        raise ValueError("This package was built for x86_64")
    release = docker("exec",container,"cat",ROOT+"/bin/version.txt",capture=True).decode().strip()
    if release not in ("V1.2.0","V1.2.0.0"):
        raise ValueError("This package requires CosmoEdge v1.2.0")
    engine_hash = docker("exec",container,"sha256sum",ENGINE,capture=True).decode().split()[0]
    supported = (PACKAGE/"supported-engine.sha256").read_text().split()
    if engine_hash not in supported:
        raise ValueError("Unsupported engine build. Rebuild the source patch against this distribution.")
    state = {"project":project,"service":service,"files":files,"container":container,"config":str(config)}
    if SERVICE in docker(*compose_command(state, False),"config","--services",capture=True).decode().split():
        raise ValueError("VSS access is already configured by another installation")
    for existing in info["Mounts"]:
        if existing["Destination"] in (ENGINE,NGINX,ROOT+"/web/assets",ROOT+"/web/js/videoPlay",ROOT+"/web/index.html"):
            raise ValueError("Existing mount overlaps plugin files: "+existing["Destination"])
    source = docker("exec",container,"cat",NGINX,capture=True).decode()
    if source.count("server_name localhost;") != 1:
        raise ValueError("Unrecognized nginx server block")
    location = (PACKAGE/"nginx.location").read_text()
    write(PACKAGE/"nginx.generated.conf",source.replace("server_name localhost;","server_name localhost;\n"+location,1).encode())
    files_to_mount=[
        mount(PACKAGE/"cosmo-engine",ENGINE),
        mount(PACKAGE/"nginx.generated.conf",NGINX),
        mount(PACKAGE/"web/index.html",ROOT+"/web/index.html"),
        mount(PACKAGE/"web/assets",ROOT+"/web/assets"),
        mount(PACKAGE/"web/js/videoPlay",ROOT+"/web/js/videoPlay"),
    ]
    definitions={service:{"volumes":files_to_mount},
                 SERVICE:{"image":IMAGE,"network_mode":"service:"+service,"depends_on":[service],
                          "restart":"unless-stopped","read_only":True,"cap_drop":["ALL"],
                          "security_opt":["no-new-privileges:true"],"volumes":[mount(config,"/etc/vss-access/sites.json")]}}
    write(PACKAGE/"vss-access.compose.json",json.dumps({"services":definitions},indent=2).encode())
    os.chmod(PACKAGE/"cosmo-engine",0o755)
    os.chmod(PACKAGE/"bridge-image/vss-access",0o755)
    docker("build","--network=none","-t",IMAGE,PACKAGE/"bridge-image")
    docker(*compose_command(state),"config","--quiet")
    write(state_file,json.dumps(state,indent=2).encode())
    try:
        docker(*compose_command(state),"up","-d","--no-build",service,SERVICE)
        ready(container,True)
    except BaseException:
        rollback(state)
        state_file.unlink()
        raise
    print("VSS access is active. Refresh Video Access in CosmoEdge.")

if __name__ == "__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--container",default="cosmo-x86")
    parser.add_argument("--config",type=Path)
    parser.add_argument("--uninstall",action="store_true")
    args=parser.parse_args()
    try:
        if args.uninstall:
            f=PACKAGE/STATE_NAME
            state=json.loads(f.read_text())
            rollback(state)
            f.unlink()
            print("Original CosmoEdge Compose configuration restored.")
        elif args.config:
            install(args.container,args.config)
        else:
            parser.error("--config is required for installation")
    except (ValueError,OSError,RuntimeError,subprocess.CalledProcessError) as err:
        sys.exit(str(err))
