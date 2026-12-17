package main

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"

	"craftland/internal/generation"
)

type emitterContract struct {
	TupleAssembly   bool
	EnforcePlatform bool
	IndexedUpdate   bool
}

type labProfile struct {
	generation.Compatibility
	emitterContract
}

//go:embed compiler_profiles.json
var compilerProfilesJSON []byte

func compilerContract(exe, editorGen string) (*generation.Context, emitterContract, error) {
	var lab []labProfile
	if err := json.Unmarshal(compilerProfilesJSON, &lab); err != nil {
		return nil, emitterContract{}, err
	}
	profiles := slices.Clone(generation.Profiles)
	for _, p := range lab {
		profiles = append(profiles, p.Compatibility)
	}
	ctx, err := generation.NewGenerationFromProfiles(exe, editorGen, profiles)
	if err != nil {
		return nil, emitterContract{}, err
	}
	for _, p := range lab {
		if p.Toolchain == ctx.Profile.Toolchain {
			return ctx, p.emitterContract, nil
		}
	}
	return ctx, emitterContract{}, nil
}

func declarationPlatform(decl *gnode) string {
	if decl != nil {
		for _, child := range decl.Children {
			if !strings.HasPrefix(child.Rule, "decorator") {
				continue
			}
			switch tokTextJoined(child) {
			case "[platform_client]":
				return "client"
			case "[platform_server]":
				return "server"
			}
		}
	}
	return ""
}

func (c *graphCtx) checkPlatform(platform, name, pos string) {
	if platform == "" || c.platform == "" || platform == c.platform ||
		c.alloc == nil || c.alloc.editor == nil || !c.alloc.editor.contract.EnforcePlatform {
		return
	}
	kind := "CallNonServerMetaWithServer"
	if c.platform == "client" {
		kind = "CallNonClientMetaWithClient"
	}
	c.unres("Error_" + kind + ":" + name + ":" + pos)
}
