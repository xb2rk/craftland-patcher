
import os, sys, subprocess, time, shutil, json, hashlib
sys.stdout.reconfigure(encoding="utf-8", errors="replace")
BASE="C:/Users/hoangtuan.ngo_ctv/AppData/Local/Temp/opencode/craftland-perf"
PROJ=BASE+"/wrapper-test/projUi"
PH2=BASE+"/subagents2/code-phase2"
REL=BASE+"/wrapper-test/release"
WRAP=REL+"/fccompile_external.exe"
EGEN=PROJ+"/Temp/UGCLanguage/editorGen"
GOOD=PH2+"/editorGen-good"
TESTLOCAL=PH2+"/localappdata-remap1"
CACHE=TESTLOCAL+"/craftland-fccompile-cache"
ARGS=["-i","Assets","-o","Temp/UGCLanguage/compiled","-e","Temp/UGCLanguage/editorGen","-s","Temp/UGCLanguage/editorGen/EditorGenSymbol.json","-g","-bnd","-----------boundary-----------","-d"]
NL=chr(10)
mode = sys.argv[1] if len(sys.argv)>1 else "A"
EXE = r"D:/Craftland Projects/_patch-sources/fccompile-wrapper/fccompile_wrapper.exe"
shutil.copy2(EXE,WRAP)
if mode == "A":
    if os.path.exists(TESTLOCAL): shutil.rmtree(TESTLOCAL)
    os.makedirs(TESTLOCAL)
def reset_state(spoil_to=None):
    comp=os.path.join(PROJ,"Temp","UGCLanguage","compiled")
    if os.path.isdir(comp):
        for fn in os.listdir(comp):
            pp=os.path.join(comp,fn)
            if os.path.isfile(pp): os.remove(pp)
    if os.path.isdir(EGEN): shutil.rmtree(EGEN)
    shutil.copytree(GOOD,EGEN)
    for fn in os.listdir(PROJ):
        if fn.endswith(".fcc") and os.path.isfile(os.path.join(PROJ,fn)): os.remove(os.path.join(PROJ,fn))
    if spoil_to:
        sp=os.path.join(EGEN,"EditorGenSymbol.json")
        t=open(sp,encoding="utf-8",errors="replace").read()
        key="EDITOR_GEN_RESOURCE_REGISTERATION_ID"
        i=t.find(key)
        assert i>=0
        j=i+len(key); k=j
        while k<len(t) and (t[k].isalnum() or t[k] in "_-"):
            k+=1
        old=t[j:k]
        assert len(old)==len(spoil_to), (old, spoil_to)
        t=t[:j]+spoil_to+t[k:]
        open(sp,"w",encoding="utf-8").write(t)
        print(f"  [spoil] suffix {old} -> {spoil_to}")
def shadow():
    lp=os.path.join(CACHE,"shadow-log.jsonl")
    out=[]
    if os.path.exists(lp):
        for line in open(lp,encoding="utf-8"):
            try: out.append(json.loads(line))
            except Exception: pass
    return out
def run_wrapper(label, spoil_to=None):
    reset_state(spoil_to=spoil_to)
    before=len(shadow())
    t0=time.time()
    env=dict(os.environ); env.pop("FCC_STUB_SERVE",None); env.pop("FCC_STUB_SHADOW",None)
    env["FCC_WRAPPER_DEBUG"]="1"; env["LOCALAPPDATA"]=TESTLOCAL
    r=subprocess.run([WRAP]+ARGS,cwd=PROJ,capture_output=True,text=True,errors="replace",env=env)
    sh=shadow(); rec=sh[-1] if len(sh)>before else {}
    print(f"{label}: exit={r.returncode} wall={time.time()-t0:.1f}s verdict={rec.get('verdict')} regRemap={rec.get('regIDRemappedFiles')} old={str(rec.get('regIDOld',''))[-12:]} new={str(rec.get('regIDNew',''))[-12:]}", flush=True)
    return r,rec
def count_suffix(suffix):
    needle=("EDITOR_GEN_RESOURCE_REGISTERATION_ID"+suffix).encode()
    comp=os.path.join(PROJ,"Temp","UGCLanguage","compiled")
    hits=0; files=0
    for fn in os.listdir(comp):
        pp=os.path.join(comp,fn)
        if os.path.isfile(pp):
            try: b=open(pp,"rb").read()
            except Exception: continue
            c=b.count(needle)
            if c: hits+=c; files+=1
    return hits, files
if mode == "A":
    run_wrapper("A-baseline")
elif mode == "B":
    run_wrapper("B-cross-session-spoiled-suffix-noedit", spoil_to="eulk8cxax")
    print("  blobs old(eulk8cxa0):", count_suffix("eulk8cxa0"), "new(eulk8cxax):", count_suffix("eulk8cxax"))
elif mode == "C":
    zombie=os.path.join(PROJ,"Assets/Scripts/Components/Client_ZombieVisual.fcg")
    orig=open(zombie,encoding="utf-8",errors="replace").read()
    open(zombie,"w",encoding="utf-8").write(orig.rstrip()+NL+"// remap-c-edit"+NL)
    run_wrapper("C-cross-session-spoiled-suffix-edit", spoil_to="eulk8cxay")
    print("  blobs old(eulk8cxa0):", count_suffix("eulk8cxa0"), "new(eulk8cxay):", count_suffix("eulk8cxay"))
    open(zombie,"w",encoding="utf-8").write(orig)
    print("zombie restored")
