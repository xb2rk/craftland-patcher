"""Historical sandbox probe: BigDecimal comment edit through the wrapper (superseded by run_sandbox_suite.py)."""

import os, sys, subprocess, time, shutil, json, hashlib
sys.stdout.reconfigure(encoding="utf-8", errors="replace")
BASE="C:/Users/hoangtuan.ngo_ctv/AppData/Local/Temp/opencode/craftland-perf"
PROJ=BASE+"/wrapper-test/projUi"
PH2=BASE+"/subagents2/code-phase2"
REL=BASE+"/wrapper-test/release"
WRAP=REL+"/fccompile_external.exe"
EGEN=PROJ+"/Temp/UGCLanguage/editorGen"
GOOD=PH2+"/editorGen-good"
TESTLOCAL=PH2+"/localappdata-probe1"
CACHE=TESTLOCAL+"/craftland-fccompile-cache"
shutil.copy2(BASE+"/wrapper-src/fccompile_wrapper.exe",WRAP)
print("sandbox wrapper sha:", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12], flush=True)
ARGS=["-i","Assets","-o","Temp/UGCLanguage/compiled","-e","Temp/UGCLanguage/editorGen","-s","Temp/UGCLanguage/editorGen/EditorGenSymbol.json","-g","-bnd","-----------boundary-----------","-d"]
NL=chr(10)
GARDEN=os.path.join(PROJ,"Assets","Scripts","Triggers","Server_GardenInteractionTrigger.fcg")
BIG_REL="Assets/Scripts/Utils/BigDecimal.fcg"
BIG=os.path.join(PROJ,"Assets","Scripts","Utils","BigDecimal.fcg")
print("bigdecimal exists:", os.path.isfile(BIG), os.path.getsize(BIG) if os.path.isfile(BIG) else "")
# restore Garden to C4 snapshot content (re-add probe local line) so only BigDecimal differs from prev snapshot
gtxt=open(GARDEN,encoding="utf-8",errors="replace").read()
anchor="var _GardenOwnerUID string = _GardenOwner<Player>.UserUID"
if "_probeLocal" not in gtxt:
    idx=gtxt.find(anchor)
    assert idx>=0
    le=gtxt.find(NL,idx)
    gtxt=gtxt[:le+1]+"    var _probeLocal int = 7"+NL+gtxt[le+1:]
    open(GARDEN,"w",encoding="utf-8").write(gtxt)
    print("garden restored to C4 content")
else:
    print("garden already at C4 content")
BIG_ORIG=open(BIG,encoding="utf-8",errors="replace").read()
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
open(BIG,"w",encoding="utf-8").write(BIG_ORIG.rstrip()+NL+"// v98-bigdecimal-probe"+NL)
reset_state()
before=len(shadow())
t0=time.time()
env=dict(os.environ); env.pop("FCC_STUB_SERVE",None); env.pop("FCC_STUB_SHADOW",None)
env["FCC_WRAPPER_DEBUG"]="1"; env["LOCALAPPDATA"]=TESTLOCAL
r=subprocess.run([WRAP]+ARGS,cwd=PROJ,capture_output=True,text=True,errors="replace",env=env)
rec=shadow()[-1] if len(shadow())>before else {}
print(f"BIGDECIMAL comment edit: exit={r.returncode} wall={time.time()-t0:.1f}s verdict={rec.get('verdict')} stubServe={rec.get('stubServe')} stubSec={rec.get('stubSec')} closure={rec.get('closureGraphs')} stubAttempt={rec.get('stubAttemptVerdict')}")
open(BIG,"w",encoding="utf-8").write(BIG_ORIG)
shutil.copy2(PH2+"/fccompile_v9_backup3.exe",WRAP)
print("sandbox release restored sha:", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12])
print("bigdecimal content restored")
