// SPDX-FileCopyrightText: The halogenOS Project
// SPDX-License-Identifier: Apache-2.0

package android

import (
	"strings"
	"testing"

	"github.com/google/blueprint/proptools"
)

type buildTypeFolderTestProperties struct {
	Cflags []string
}

type buildTypeFolderTestModule struct {
	ModuleBase
	DefaultableModuleBase
	properties buildTypeFolderTestProperties
}

func (m *buildTypeFolderTestModule) GenerateAndroidBuildActions(ctx ModuleContext) {
	ctx.Build(pctx, BuildParams{
		Rule:   TouchRule,
		Output: PathForModuleOut(ctx, "out"),
	})
}

func buildTypeFolderTestModuleFactory() Module {
	m := &buildTypeFolderTestModule{}
	m.AddProperties(&m.properties)
	InitAndroidArchModule(m, HostAndDeviceSupported, MultilibFirst)
	InitDefaultableModule(m)
	return m
}

type buildTypeFolderTestDefaults struct {
	ModuleBase
	DefaultsModuleBase
}

func buildTypeFolderTestDefaultsFactory() Module {
	d := &buildTypeFolderTestDefaults{}
	d.AddProperties(&buildTypeFolderTestProperties{})
	InitDefaultsModule(d)
	return d
}

func TestBuildTypeFolderIgnoresDefaultsDependencies(t *testing.T) {
	t.Parallel()
	result := GroupFixturePreparers(
		PrepareForTestWithArchMutator,
		PrepareForTestWithDefaults,
		PrepareForTestWithVariables,
		FixtureRegisterWithContext(func(ctx RegistrationContext) {
			ctx.RegisterModuleType("build_type_folder_test", buildTypeFolderTestModuleFactory)
			ctx.RegisterModuleType("build_type_folder_defaults", buildTypeFolderTestDefaultsFactory)
		}),
		FixtureModifyProductVariables(func(variables FixtureProductVariables) {
			variables.Debuggable = proptools.BoolPtr(true)
		}),
	).RunTestWithBp(t, `
		build_type_folder_defaults {
			name: "shared_defaults",
			product_variables: {
				debuggable: {
					cflags: ["-DDEBUGGABLE=1"],
				},
			},
		}

		build_type_folder_test {
			name: "dual_mod",
			defaults: ["shared_defaults"],
			host_supported: true,
		}
	`)

	deviceMod := result.ModuleForTests(t, "dual_mod", "android_arm64_armv8-a")
	deviceFolder, ok := OtherModuleProvider(result.TestContext, deviceMod.Module(), buildTypeFolderProvider)
	if !ok {
		t.Fatalf("device variant missing buildTypeFolderProvider")
	}
	if !strings.HasSuffix(deviceFolder.OutSubDir, "_debuggable") {
		t.Errorf("device variant OutSubDir = %q, want _debuggable suffix", deviceFolder.OutSubDir)
	}

	hostMod := result.ModuleForTests(t, "dual_mod", result.Config.BuildOS.String()+"_x86_64")
	hostFolder, ok := OtherModuleProvider(result.TestContext, hostMod.Module(), buildTypeFolderProvider)
	if !ok {
		t.Fatalf("host variant missing buildTypeFolderProvider")
	}
	if strings.Contains(hostFolder.OutSubDir, "debuggable") {
		t.Errorf("host variant OutSubDir = %q, must not inherit debuggable from defaults", hostFolder.OutSubDir)
	}

	defaultsMod := result.ModuleForTests(t, "shared_defaults", "")
	defaultsFolder, ok := OtherModuleProvider(result.TestContext, defaultsMod.Module(), buildTypeFolderProvider)
	if !ok {
		t.Fatalf("defaults module missing buildTypeFolderProvider")
	}
	if defaultsFolder.Values != 0 {
		t.Errorf("defaults module Values = %v, want 0", defaultsFolder.Values)
	}
}
