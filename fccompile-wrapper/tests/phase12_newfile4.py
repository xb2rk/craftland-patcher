"""Historical sandbox matrix: add/edit/delete/rename .fcg files and manifest registration (superseded by run_sandbox_suite.py)."""

import os, sys, subprocess, time, shutil, json, hashlib, importlib.util
sys.stdout.reconfigure(encoding="utf-8", errors="replace")
BASE="C:/Users/hoangtuan.ngo_ctv/AppData/Local/Temp/opencode/craftland-perf"
PROJ=BASE+"/wrapper-test/projUi"
PH2=BASE+"/subagents2/code-phase2"
REL=BASE+"/wrapper-test/release"
WRAP=REL+"/fccompile_external.exe"
EGEN=PROJ+"/Temp/UGCLanguage/editorGen"
GOOD=PH2+"/editorGen-good"
TESTLOCAL=PH2+"/localappdata-new3"
CACHE=TESTLOCAL+"/craftland-fccompile-cache"
shutil.copy2(BASE+"/wrapper-src/fccompile_wrapper.exe",WRAP)
print("sandbox wrapper sha:", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12], flush=True)
if os.path.exists(TESTLOCAL): shutil.rmtree(TESTLOCAL)
os.makedirs(TESTLOCAL)
ARGS=["-i","Assets","-o","Temp/UGCLanguage/compiled","-e","Temp/UGCLanguage/editorGen","-s","Temp/UGCLanguage/editorGen/EditorGenSymbol.json","-g","-bnd","-----------boundary-----------","-d"]
spec=importlib.util.spec_from_file_location("canonx", BASE+"/subagents2/stub-research/canon_compare.py")
canon=importlib.util.module_from_spec(spec); spec.loader.exec_module(canon)
NL=chr(10)
CLONE_REL="Assets/Scripts/Triggers/Server_GardenInteractionTrigger2.fcg"
CLONE=os.path.join(PROJ,"Assets","Scripts","Triggers","Server_GardenInteractionTrigger2.fcg")
BROKEN_REL="Assets/Scripts/Triggers/Server_BrokenNew.fcg"
BROKEN=os.path.join(PROJ,"Assets","Scripts","Triggers","Server_BrokenNew.fcg")
GARDEN=os.path.join(PROJ,"Assets","Scripts","Triggers","Server_GardenInteractionTrigger.fcg")
GRAVE="Assets"+"/Scripts/Triggers/Server_GardenInteractionTrigger.fcg"
MOVED=os.path.join(PROJ,"Assets","Scripts","Triggers","Server_GardenInteractionTriggerMoved.fcg")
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
    print(f"{label}: exit={r.returncode} wall={wall:.1f}s verdict={rec.get('verdict')} stubServe={rec.get('stubServe')} stubSec={rec.get('stubSec')} added={rec.get('added')} stubAttempt={rec.get('stubAttemptVerdict')} stubUnmapped={rec.get('stubUnmappedSample')}", flush=True)
    if r.returncode!=0:
        print("  stderr tail:", (r.stderr or "")[-400:].replace(NL," | "), flush=True)
        print("  stdout tail:", (r.stdout or "")[-400:].replace(NL," | "), flush=True)
    return r,rec
def served_manifest():
    """Load the served ScriptManifest.json from the fixture compiled dir."""
    return json.load(open(os.path.join(PROJ,"Temp","UGCLanguage","compiled","ScriptManifest.json"),encoding="utf-8"))
def append_comment(rel, text):
    """Append a comment line to a fixture source file."""
    pf=os.path.join(PROJ,rel)
    txt=open(pf,encoding="utf-8",errors="replace").read()
    open(pf,"w",encoding="utf-8").write(txt.rstrip()+NL+text+NL)
def check_manifest(label, expect_clone):
    """Check clone presence in the served manifest and print the verdict."""
    m=served_manifest()
    g2p=m.get("GraphID2Path",{})
    hits={k:v for k,v in g2p.items() if v=="./"+CLONE_REL}
    sd=m.get("ScriptDepend",{})
    ok=True
    if expect_clone:
        if not hits: print(f"  MANIFEST {label}: FAIL clone gid missing"); return None,False
        gid=list(hits.keys())[0]
        entry=sd.get(gid)
        if entry is None: print(f"  MANIFEST {label}: FAIL clone ScriptDepend missing gid={gid[:20]}"); return m,False
        bad=[s for s in (entry.get("Scripts") or []) if s not in g2p and not canon.dec_name(s).endswith((".fcc",".fcgt"))]
        print(f"  MANIFEST {label}: clone gid ok, entry keys={sorted(entry.keys())} EventItems={entry.get('EventItems')} ComponentItems={entry.get('ComponentItems')} EnumItems={entry.get('EnumItems')} ScriptsN={len(entry.get('Scripts') or [])} badScriptGids={bad}")
        ok = not bad
    else:
        print(f"  MANIFEST {label}: clone present={bool(hits)} graphs={len(g2p)} (expect absent)")
        ok = not hits
    return m,ok
for pth in (CLONE,BROKEN):
    if os.path.isfile(pth): os.remove(pth)
r0,rec0=run_wrapper("N0-baseline")
m0,_=check_manifest("N0", False)
src_txt=open(GARDEN,encoding="utf-8",errors="replace").read()
open(CLONE,"w",encoding="utf-8").write(src_txt.replace("Server_GardenInteractionTrigger","Server_GardenInteractionTrigger2"))
print("clone created")
r1,rec1=run_wrapper("N1-add-clone")
m1,ok1=check_manifest("N1", True)
if m1:
    changed_g2p=[k for k in g2p if False] if False else None
    prev_g2p=m0.get("GraphID2Path",{}); new_g2p=m1.get("GraphID2Path",{})
    altered=[k for k in prev_g2p if new_g2p.get(k)!=prev_g2p[k]]
    print(f"  MANIFEST N1 vs N0: prev entries altered={altered[:5]} n={len(altered)} prevSD altered check:")
    psd=m0.get("ScriptDepend",{}); nsd=m1.get("ScriptDepend",{})
    sd_alt=[k for k in psd if json.dumps(nsd.get(k),sort_keys=True)!=json.dumps(psd[k],sort_keys=True)]
    print(f"    ScriptDepend prev entries altered n={len(sd_alt)} sample={sd_alt[:3]}")
    print(f"    graphs {len(prev_g2p)} -> {len(new_g2p)}")
append_comment(CLONE_REL,"// v98-clone-edit")
append_comment("Assets/Scripts/Components/Client_ZombieVisual.fcg","// v98-zombie-edit")
r2,rec2=run_wrapper("N2-clone-edit+zombie")
m2,ok2=check_manifest("N2", True)
os.remove(CLONE)
r3,rec3=run_wrapper("N3-clone-deleted")
m3,ok3=check_manifest("N3", False)
append_comment("Assets/Scripts/UI/Server_UIChangelog.fcg","// v98-changelog-sanity")
r4,rec4=run_wrapper("N4-changelog-regression")
open(BROKEN,"w",encoding="utf-8").write('graph Server_BrokenNew {\n func Broken( { syntax error here\n}\n')
r5,rec5=run_wrapper("N5-broken-new-file")
print(f"  N5 expect exit!=0: {'OK' if r5.returncode!=0 else 'FAIL'}")
os.remove(BROKEN)
append_comment("Assets/Scripts/Components/Client_ZombieVisual.fcg","// v98-zombie-after-broken")
r6,rec6=run_wrapper("N6-zombie-after-broken-removed")
open(CLONE,"w",encoding="utf-8").write(src_txt.replace("Server_GardenInteractionTrigger","Server_GardenInteractionTrigger2"))
r7a,rec7a=run_wrapper("N7a-add-clone-again")
m7a,ok7a=check_manifest("N7a", True)
clone_txt=open(CLONE,encoding="utf-8",errors="replace").read()
clone3=os.path.join(PROJ,"Assets","Scripts","Triggers","Server_GardenInteractionTrigger3.fcg")
open(clone3,"w",encoding="utf-8").write(clone_txt.replace("Server_GardenInteractionTrigger2","Server_GardenInteractionTrigger3"))
os.remove(CLONE)
r7b,rec7b=run_wrapper("N7b-rename-clone")
print('  N7b rename fallback-to-full exit0:', 'OK' if r7b.returncode==0 else 'FAIL')
mm=served_manifest(); g2p2=mm.get('GraphID2Path',{})
print(" clone3 present:", any(v.endswith("Trigger3.fcg") for v in g2p2.values()), "clone2 present:", any(v.endswith("Trigger2.fcg") for v in g2p2.values()))
os.remove(clone3)
shutil.copy2(PH2+"/fccompile_v9_backup3.exe",WRAP)
print("sandbox release restored sha:", hashlib.sha256(open(WRAP,"rb").read()).hexdigest()[:12])
print("--- verdict sequence ---")
for rec in shadow(): print(rec.get("ts"), rec.get("verdict"), "stub=",rec.get("stubServe"), "added=",rec.get("added"))
