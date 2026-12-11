
import os, sys, subprocess, time, shutil, json, hashlib
sys.stdout.reconfigure(encoding="utf-8", errors="replace")
BASE="C:/Users/hoangtuan.ngo_ctv/AppData/Local/Temp/opencode/craftland-perf"
PROJ=BASE+"/wrapper-test/projUi"
PH2=BASE+"/subagents2/code-phase2"
REL=BASE+"/wrapper-test/release"
WRAP=REL+"/fccompile_external.exe"
EGEN=PROJ+"/Temp/UGCLanguage/editorGen"
GOOD=PH2+"/editorGen-good"
TESTLOCAL=PH2+"/localappdata-stab1"
CACHE=TESTLOCAL+"/craftland-fccompile-cache"
shutil.copy2(r"D:/Craftland Projects/_patch-sources/fccompile-wrapper/fccompile_wrapper.exe",WRAP)
print("exe sha:", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12], flush=True)
if os.path.exists(TESTLOCAL): shutil.rmtree(TESTLOCAL)
os.makedirs(TESTLOCAL)
ARGS=["-i","Assets","-o","Temp/UGCLanguage/compiled","-e","Temp/UGCLanguage/editorGen","-s","Temp/UGCLanguage/editorGen/EditorGenSymbol.json","-g","-bnd","-----------boundary-----------","-d"]
NL=chr(10)
def reset_state():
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
    lp=os.path.join(CACHE,"shadow-log.jsonl")
    out=[]
    if os.path.exists(lp):
        for line in open(lp,encoding="utf-8"):
            try: out.append(json.loads(line))
            except Exception: pass
    return out
def snapcheck(label):
    if not os.path.isdir(CACHE):
        print(label, "no cache dir"); return
    for d in sorted(os.listdir(CACHE)):
        dp=os.path.join(CACHE,d)
        if os.path.isdir(dp):
            comp=os.path.join(dp,"compiled")
            n=len(os.listdir(comp)) if os.path.isdir(comp) else -1
            print(f" {label} snap {d[:12]} files={n} manifest={os.path.isfile(os.path.join(comp,'ScriptManifest.json'))}")
def run_wrapper(label):
    reset_state()
    before=len(shadow())
    t0=time.time()
    env=dict(os.environ); env.pop("FCC_STUB_SERVE",None); env.pop("FCC_STUB_SHADOW",None)
    env["FCC_WRAPPER_DEBUG"]="1"; env["LOCALAPPDATA"]=TESTLOCAL
    r=subprocess.run([WRAP]+ARGS,cwd=PROJ,capture_output=True,text=True,errors="replace",env=env)
    sh=shadow(); rec=sh[-1] if len(sh)>before else {}
    print(f"{label}: exit={r.returncode} wall={time.time()-t0:.1f}s verdict={rec.get('verdict')}", flush=True)
    snapcheck(label)
    return r
run_wrapper("S0-baseline")
run_wrapper("S1-nochange-expect-HIT")
zombie=os.path.join(PROJ,"Assets/Scripts/Components/Client_ZombieVisual.fcg")
orig=open(zombie,encoding="utf-8",errors="replace").read()
open(zombie,"w",encoding="utf-8").write(orig.rstrip()+NL+"// stab-edit"+NL)
run_wrapper("S2-fcg-edit-expect-PASS")
open(zombie,"w",encoding="utf-8").write(orig)
print("zombie restored")
