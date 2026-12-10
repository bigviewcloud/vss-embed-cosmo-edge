"""Assemble the installable tar.gz using the verified release build directory."""
import argparse
import hashlib
import json
import shutil
import subprocess
import tarfile
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
NAME = "bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64"

def copy(src, dest):
    dest.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(src, dest)

def build(work, player, output):
    with tempfile.TemporaryDirectory() as temp:
        package = Path(temp) / NAME
        package.mkdir()
        for name in ["README.md","install.py","nginx.location","sites.example.json","supported-engine.sha256"]:
            copy(HERE/name,package/name)
        for name in ["cosmo-engine","vss-access","ca-certificates.crt"]:
            copy(work/name,package/name if name=="cosmo-engine" else package/"bridge-image"/name)
        copy(HERE/"Dockerfile",package/"bridge-image/Dockerfile")
        web=work/"web-source/src/web/dist"
        copy(web/"index.html",package/"web/index.html")
        shutil.copytree(web/"assets",package/"web/assets")
        sdk_files=["common.js","webgl.js","BigviewPlayer.js","bigview_media.js","bigview_decoder.js","audio-worklet-processor.js","voice_capture_worklet.js"]
        sdk_files += [f"BigviewMediaSDK_{arch}_{threads}.{ext}" for arch in ("m32","m64") for threads in ("st","mt") for ext in ("js","wasm")]
        for name in sdk_files:
            copy(player/name,package/"web/js/videoPlay"/name)
        for name in ["LICENSE","NOTICE"]:
            copy(work/"web-source"/name,package/"licenses/cosmoedge"/name)
        copy(HERE/"cosmo-engine.patch",package/"source/cosmo-engine.patch")
        copy(HERE/"cosmo-web.patch",package/"source/cosmo-web.patch")
        shutil.copytree(HERE/"bridge",package/"source/bridge",ignore=shutil.ignore_patterns("*.exe","*.test","__pycache__"))
        shutil.copytree(HERE/"web",package/"source/web")
        modules=subprocess.check_output([str(work/"go/bin/go.exe"),"list","-m","-json","all"],cwd=HERE/"bridge",
            env={**__import__('os').environ,"GOMODCACHE":str(work/"go-mod")}).decode()
        decoder=json.JSONDecoder()
        while modules.strip():
            modules=modules.lstrip()
            mod,end=decoder.raw_decode(modules)
            modules=modules[end:]
            if not mod.get("Dir") or mod.get("Main"):
                continue
            for f in Path(mod["Dir"]).glob("LICENSE*"):
                if f.is_file():
                    copy(f,package/"licenses/go"/mod["Path"]/f.name)
        copy(work/"go/LICENSE",package/"licenses/go-runtime/LICENSE")
        npm=work/"web-source/src/web/node_modules"
        for manifest in npm.glob("**/package.json"):
            # Copy package root license notices only, excluding nested sample projects.
            rel=manifest.parent.relative_to(npm)
            if len(rel.parts)>2 or (len(rel.parts)==2 and not rel.parts[0].startswith("@")): continue
            for f in manifest.parent.iterdir():
                if f.is_file() and f.name.lower().startswith(("license","licence","notice")):
                    copy(f,package/"licenses/web"/rel/f.name)
        files=sorted(p for p in package.rglob("*") if p.is_file())
        (package/"SHA256SUMS").write_text("".join(hashlib.sha256(f.read_bytes()).hexdigest()+"  "+f.relative_to(package).as_posix()+"\n" for f in files),encoding="utf8")
        output.mkdir(parents=True,exist_ok=True)
        target=output/(NAME+".tar.gz")
        with tarfile.open(target.with_suffix(".part"),"w:gz",compresslevel=5) as tar:
            def modes(info):
                if info.isdir() or Path(info.name).name in {"cosmo-engine","vss-access","install.py"}: info.mode=0o755
                else: info.mode=0o644
                return info
            tar.add(package,arcname=NAME,filter=modes)
        target.with_suffix(".part").replace(target)
        print(target)

if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("build",type=Path)
    parser.add_argument("player",type=Path)
    parser.add_argument("output",type=Path)
    args=parser.parse_args()
    build(args.build.resolve(),args.player.resolve(),args.output.resolve())
