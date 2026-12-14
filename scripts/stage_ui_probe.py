"""Generate a separate diagnostic copy for PVZ UI-sync. Never edit the source project."""

import argparse
import re
import shutil
from pathlib import Path


def once(source, anchor, value):
    if source.count(anchor) != 1:
        raise ValueError(f"unexpected number of anchors for {anchor!r}")
    return source.replace(anchor, value)


def instrument(text, name, lean=False):
    client = name.startswith("Client")
    side = "client" if client else "server"
    now = "GetLocalTimestampMs()" if client else "GetServerTimestampMs()"

    def span(code, stage, ui="uiType", indent="    "):
        var = "probe" + stage.title()
        return (
            indent
            + f"var {var} int64 = {now}\n"
            + code
            + "\n"
            + indent
            + f'LogInfo("[U73] {side} {stage} " + {ui} + " " + {var} + " " + {now})'
        )

    if name.endswith("HudManager"):
        if not client and re.search(r"(?m)^\s*wait WarmHeavyUIs", text):
            raise ValueError("WarmHeavyUIs is not off")
        code = (
            "    CreateCustomUIClient(out var ui, _RES_BY_UI_TYPE[uiType])"
            if client
            else "    CreateCustomUI(out var ui, _Owner, resUI)"
        )
        for full, stage in [(code, "create"), ("    _InitUI(uiType, ui)", "init")]:
            text = once(text, full, span(full, stage))
        if client:
            code = "    CreateCustomUIClient(out var loadingUI, EResUI.LoadingScreenUI)"
            text = once(text, code, span(code, "loading", '"LoadingScreen"'))
        else:
            code = "    _SetPrimaryVisible(uiType, ui, true)"
            text = once(text, code, span(code, "show"))
            code = "    EnsureUI(uiType)\n    TransitionBusy = true"
            text = once(
                text,
                code,
                span("    EnsureUI(uiType)", "ensure") + "\n    TransitionBusy = true",
            )
        return text
    shop = name == "Server_UISeedShop"
    ui = '"SeedShop"' if shop else '"Inventory"'
    anchor = "    CacheRootWidgets()"
    text = once(text, anchor, span(anchor, "lookup", ui))
    if shop and lean:
        # The visible refresh already calls EnsureShopItemNodes(displayCount).
        if "    EnsureShopItemNodes(displayCount)" not in text:
            raise ValueError("missing shop growth")
        text = once(
            text,
            "    EnsureShopItemNodes(5)",
            "    // Grow from the authored slot to the actual shelf at first refresh.",
        )
    template = "SeedShopGrid_ItemNodeTemplate" if shop else "InventoryGrid_ItemTemplate"
    loop = (
        "    while List.Length(_GridNodes) < "
        + ("neededCount" if shop else "ITEM_GRID_PER_PAGE")
        + " {"
    )
    start = text.index(loop)
    end = text.index("\n  }", start)
    body = text[start:end]
    clone = f"      StdLibrary.Clone(out var clonedEntity, {template})"
    body = once(
        body,
        clone,
        "      var probeOne int64 = "
        + now
        + "\n"
        + clone
        + '\n      probeClonePairs = probeClonePairs + probeOne + "," + '
        + now
        + ' + ";"',
    )
    block = (
        '    var probeClonePairs string = ""\n    var probeSlots int = List.Length(_GridNodes)\n'
        + span(body, "pool", ui)
        + f'\n    LogInfo("[U73] server clones " + {ui} + " " + ToString(List.Length(_GridNodes) - probeSlots) + " " + probeClonePairs)'
    )
    text = text[:start] + block + text[end:]
    return text


def stage(project, out, lean):
    project = project.resolve()
    out = out.resolve()
    if out.is_relative_to(project) or out.exists():
        raise ValueError("output must be a new path outside the source project")
    ui = Path("Assets/Scripts/UI")
    names = [
        "Client_HudManager",
        "Server_HudManager",
        "Server_UIInventory",
        "Server_UISeedShop",
    ]
    changes = {
        name: instrument(
            (project / ui / (name + ".fcg")).read_text(encoding="utf-8"), name, lean
        )
        for name in names
    }
    out.mkdir(parents=True)
    for folder in (
        "Assets",
        "ProjectSettings",
        "Libraries",
        "Temp/UGCLanguage/editorGen",
    ):
        shutil.copytree(project / folder, out / folder)
    for f in ("Assets.meta", "main.gproj", "Temp/UGCLanguage/fcconfig.json"):
        shutil.copyfile(project / f, out / f)
    for f in (out / "Temp/UGCLanguage/editorGen").glob("*.fcc"):
        shutil.copyfile(f, out / f.name)
    for name, source in changes.items():
        (out / ui / (name + ".fcg")).write_text(source, encoding="utf-8")
    (out / "UI-PROBE-DO-NOT-PUBLISH.txt").write_text(
        "Diagnostic only. Same project identity as original. Do not publish.",
        encoding="utf-8",
    )
    print(out)


if __name__ == "__main__":
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("project", type=Path)
    args.add_argument("out", type=Path)
    args.add_argument("--lean", action="store_true")
    cfg = args.parse_args()
    stage(cfg.project, cfg.out, cfg.lean)
