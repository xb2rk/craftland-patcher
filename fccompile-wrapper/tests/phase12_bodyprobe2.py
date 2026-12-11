"""Historical sandbox probe part 2: param rename, literal change, local-var and helper-removal edits (superseded by run_sandbox_suite.py)."""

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
print("sandbox wrapper sha (persisted from prev run):", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12], flush=True)
ARGS=["-i","Assets","-o","Temp/UGCLanguage/compiled","-e","Temp/UGCLanguage/editorGen","-s","Temp/UGCLanguage/editorGen/EditorGenSymbol.json","-g","-bnd","-----------boundary-----------","-d"]
NL=chr(10)
GARDEN=os.path.join(PROJ,"Assets","Scripts","Triggers","Server_GardenInteractionTrigger.fcg")
CUR=open(GARDEN,encoding="utf-8",errors="replace").read()
assert "ProbeHelperUnused" in CUR, "expected B3 state on disk"
print("starting state: helper present, calls:", CUR.count("ProbeHelperUnused"), "gardenIndex count:", CUR.count("gardenIndex"), flush=True)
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
def run_wrapper(label):
    """Run the sandbox wrapper once and return (result, shadow record)."""
    reset_state()
    before=len(shadow())
    t0=time.time()
    env=dict(os.environ); env.pop("FCC_STUB_SERVE",None); env.pop("FCC_STUB_SHADOW",None)
    env["FCC_WRAPPER_DEBUG"]="1"; env["LOCALAPPDATA"]=TESTLOCAL
    r=subprocess.run([WRAP]+ARGS,cwd=PROJ,capture_output=True,text=True,errors="replace",env=env)
    wall=time.time()-t0
    sh=shadow(); rec=sh[-1] if len(sh)>before else {}
    print(f"{label}: exit={r.returncode} wall={wall:.1f}s verdict={rec.get('verdict')} stubServe={rec.get('stubServe')} stubSec={rec.get('stubSec')} stubAttempt={rec.get('stubAttemptVerdict')} pairMismatch={rec.get('stubPairMismatch') or rec.get('pairMismatch')} unmapped={rec.get('stubUnmappedSample') or rec.get('unmappedSample')}", flush=True)
    return r,rec
def write_garden(txt):
    """Write the GardenInteractionTrigger fixture file."""
    open(GARDEN,"w",encoding="utf-8").write(txt)
# C1 param rename only
assert CUR.count("gardenIndex")>=2
t1=CUR.replace("gardenIndex","plotIndex")
write_garden(t1)
run_wrapper("C1-param-rename-only")
# C2 literal change inside event body: true -> false in OnTriggerEnter tuple
assert t1.count("{target, true, _GardenOwnerUID, _GardenIndex}")==1
t2=t1.replace("{target, true, _GardenOwnerUID, _GardenIndex}","{target, false, _GardenOwnerUID, _GardenIndex}")
write_garden(t2)
run_wrapper("C2-event-literal-change")
# C3 add a local statement in OnTriggerEnter
anchor="var _GardenOwnerUID string = _GardenOwner<Player>.UserUID"
assert t2.count(anchor)>=1
idx=t2.find(anchor)
line_end=t2.find(NL, idx)
t3=t2[:line_end+1]+"    var _probeLocal int = 7"+NL+t2[line_end+1:]
write_garden(t3)
run_wrapper("C3-add-local-var-statement")
# C4 remove helper definition + call site
helper=NL+"  func ProbeHelperUnused() int {"+NL+"    return 42"+NL+"  }"+NL
assert helper in t3
t4=t3.replace("_GardenIndex = ProbeHelperUnused()","_GardenIndex = plotIndex").replace(helper,NL)
write_garden(t4)
run_wrapper("C4-remove-helper-and-call")
# restore pristine garden file (strip probe leftovers by reconstructing from t4 without local probe line and with original param name? keep plotIndex + false literal: sandbox disposable; just remove probe local line)
t5=t4.replace("    var _probeLocal int = 7"+NL,"")
write_garden(t5)
shutil.copy2(PH2+"/fccompile_v9_backup3.exe",WRAP)
print("sandbox release restored sha:", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12])
print("--- verdict sequence (probe1 cache, tail) ---")
for rec in shadow()[-8:]: print(rec.get("ts"), rec.get("verdict"), "stub=",rec.get("stubServe"))
