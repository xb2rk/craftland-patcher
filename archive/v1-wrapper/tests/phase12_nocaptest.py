"""Historical sandbox regression: baseline, 15-file simultaneous edit, BigDecimal (superseded by run_sandbox_suite.py)."""

import os, sys, subprocess, time, shutil, json, hashlib, glob
sys.stdout.reconfigure(encoding="utf-8", errors="replace")
BASE="C:/Users/hoangtuan.ngo_ctv/AppData/Local/Temp/opencode/craftland-perf"
PROJ=BASE+"/wrapper-test/projUi"
PH2=BASE+"/subagents2/code-phase2"
REL=BASE+"/wrapper-test/release"
WRAP=REL+"/fccompile_external.exe"
EGEN=PROJ+"/Temp/UGCLanguage/editorGen"
GOOD=PH2+"/editorGen-good"
TESTLOCAL=PH2+"/localappdata-nocap1"
CACHE=TESTLOCAL+"/craftland-fccompile-cache"
shutil.copy2(BASE+"/wrapper-src/fccompile_wrapper.exe",WRAP)
print("sandbox wrapper sha:", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12], flush=True)
if os.path.exists(TESTLOCAL): shutil.rmtree(TESTLOCAL)
os.makedirs(TESTLOCAL)
ARGS=["-i","Assets","-o","Temp/UGCLanguage/compiled","-e","Temp/UGCLanguage/editorGen","-s","Temp/UGCLanguage/editorGen/EditorGenSymbol.json","-g","-bnd","-----------boundary-----------","-d"]
NL=chr(10)
for extra in ("Assets/Scripts/Triggers/Server_GardenInteractionTrigger2.fcg","Assets/Scripts/Triggers/Server_GardenInteractionTrigger3.fcg","Assets/Scripts/Triggers/Server_BrokenNew.fcg"):
    pp=os.path.join(PROJ,extra)
    if os.path.isfile(pp): os.remove(pp)
def reset_state():
    """Reset the sandbox fixture compiled/editorGen state before a wrapper run."""
    comp=os.path.join(PROJ,"Temp","UGCLanguage","compiled")
    if os.path.isdir(comp):
        for fn in os.listdir(comp):
            pp=os.path.join(comp,fn)
            if os.path.isfile(pp): os.remove(pp)
    if os.path.isdir(EGEN): shutil.rmtree(EGEN)
    shutil.copytree(GOOD,EGEN)
    for fn in os.listdir(PROJ):
        if fn.endswith(".fcc") and os.path.isfile(os.path.join(PROJ,fn)): os.remove(os.path.join(PROJ,fn))
def shadow():
    """Read all shadow-log records from the test cache."""
    lp=os.path.join(CACHE,"shadow-log.jsonl")
    out=[]
    if os.path.exists(lp):
        for line in open(lp,encoding="utf-8"):
            try: out.append(json.loads(line))
            except Exception: pass
    return out
def run_wrapper(label, extra_env=None):
    """Run the sandbox wrapper once and return (result, shadow record)."""
    reset_state()
    before=len(shadow())
    t0=time.time()
    env=dict(os.environ); env.pop("FCC_STUB_SERVE",None); env.pop("FCC_STUB_SHADOW",None)
    env["FCC_WRAPPER_DEBUG"]="1"; env["LOCALAPPDATA"]=TESTLOCAL
    if extra_env: env.update(extra_env)
    r=subprocess.run([WRAP]+ARGS,cwd=PROJ,capture_output=True,text=True,errors="replace",env=env)
    wall=time.time()-t0
    sh=shadow(); rec=sh[-1] if len(sh)>before else {}
    print(f"{label}: exit={r.returncode} wall={wall:.1f}s verdict={rec.get('verdict')} wrapper={rec.get('wrapper')} stubServe={rec.get('stubServe')} stubSec={rec.get('stubSec')} changedN={len(rec.get('changed') or [])} stubAttempt={rec.get('stubAttemptVerdict')}", flush=True)
    return r,rec
run_wrapper("K0-baseline")
files=sorted(glob.glob(PROJ+"/Assets/**/*.fcg", recursive=True))
targets=files[:15]
print("15-file targets:")
backups={}
for f in targets:
    rel=os.path.relpath(f,PROJ).replace(os.sep,"/")
    backups[f]=open(f,encoding="utf-8",errors="replace").read()
    open(f,"w",encoding="utf-8").write(backups[f].rstrip()+NL+"// nocap-manyfile-probe"+NL)
    print("  ", rel)
run_wrapper("K1-edit-15-files-simultaneously")
for f,txt in backups.items():
    open(f,"w",encoding="utf-8").write(txt)
print("15 files restored")
BIG=os.path.join(PROJ,"Assets","Scripts","Utils","BigDecimal.fcg")
big_orig=open(BIG,encoding="utf-8",errors="replace").read()
open(BIG,"w",encoding="utf-8").write(big_orig.rstrip()+NL+"// nocap-bigdecimal-probe"+NL)
run_wrapper("K2-bigdecimal-after-restore")
open(BIG,"w",encoding="utf-8").write(big_orig)
shutil.copy2(PH2+"/fccompile_v9_backup3.exe",WRAP)
print("sandbox release restored sha:", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12])
print("--- verdict sequence ---")
for rec in shadow(): print(rec.get("ts"), rec.get("verdict"), rec.get("wrapper"), "stub=",rec.get("stubServe"), "changedN=", len(rec.get("changed") or []))
