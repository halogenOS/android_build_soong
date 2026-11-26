// Copyright 2019 Google Inc. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package android

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/google/blueprint"
	"github.com/google/blueprint/proptools"
)

//go:generate go run ../../blueprint/gobtools/codegen

func init() {
	RegisterPackageBuildComponents(InitRegistrationContext)
}

var PrepareForTestWithPackageModule = FixtureRegisterWithContext(RegisterPackageBuildComponents)

// Register the package module type.
func RegisterPackageBuildComponents(ctx RegistrationContext) {
	ctx.RegisterModuleType("package", PackageFactory)
}

// @auto-generate: gob
type packageProperties struct {
	// Specifies the default visibility for all modules defined in this package.
	Default_visibility []string
	// Specifies the default license terms for all modules defined in this package.
	Default_applicable_licenses []string
	Default_team                *string `android:"path"`
}

// @auto-generate: gob
type PackageInfo struct {
	Properties packageProperties
	// The primary licenses, may be empty, records license metadata for the module.
	PrimaryLicenses []string
}

type packagePublicSourceProperties struct {
	// Specifies the public source of the prebuilt files in this package, and in the directories
	// below it that have no package of their own, that do not name one themselves.
	Default_public_source *string
	// Limits the default_public_source to the files in these directories of the package, relative to
	// the package, such as "proprietary". The default_public_source covers every file of the package
	// when not set.
	Default_public_source_dirs []string
}

// covers reports whether the default_public_source covers the file at path in the package.
func (p packagePublicSourceProperties) covers(path string) bool {
	return defaultPublicSourceDirsCover(p.Default_public_source_dirs, path)
}

// defaultPublicSourceDirsCover reports whether the default_public_source_dirs dirs cover the file at
// path in the package, which all of them do when dirs is nil.
func defaultPublicSourceDirsCover(dirs []string, path string) bool {
	return dirs == nil || slices.ContainsFunc(dirs, func(dir string) bool {
		return strings.HasPrefix(path, dir+"/")
	})
}

// checkDirs reports the default_public_source_dirs that name no directory below the package.
func (p packagePublicSourceProperties) checkDirs(ctx blueprint.ModuleContext) {
	if p.Default_public_source_dirs != nil && p.Default_public_source == nil {
		ctx.PropertyErrorf("default_public_source_dirs", "needs default_public_source")
	}
	if p.Default_public_source_dirs != nil && len(p.Default_public_source_dirs) == 0 {
		ctx.PropertyErrorf("default_public_source_dirs", "lists no directory; leave it out to cover the whole package")
	}
	for _, dir := range p.Default_public_source_dirs {
		if !filepath.IsLocal(dir) || dir != filepath.Clean(dir) || dir == "." {
			ctx.PropertyErrorf("default_public_source_dirs", "must be a directory below the package, such as \"proprietary\", not %q", dir)
		}
		// Make reads the directories as one space-separated list.
		if strings.ContainsFunc(dir, unicode.IsSpace) {
			ctx.PropertyErrorf("default_public_source_dirs", "must not contain white space: %q", dir)
		}
	}
}

type packageModule struct {
	ModuleBase

	properties             packageProperties
	publicSourceProperties packagePublicSourceProperties
}

func (p *packageModule) GenerateAndroidBuildActions(ModuleContext) {
	// Nothing to do.
}

func (p *packageModule) DepsMutator(ctx BottomUpMutatorContext) {
	// Add the dependency to do a validity check
	if p.properties.Default_team != nil {
		ctx.AddDependency(ctx.Module(), nil, *p.properties.Default_team)
	}
	if source := p.publicSourceProperties.Default_public_source; source != nil {
		ctx.AddDependency(ctx.Module(), publicSourceTag, *source)
	}
}

func (p *packageModule) GenerateBuildActions(ctx blueprint.ModuleContext) {
	primaryLicenses := p.primaryLicensesProperty.getStrings()
	ctx.SetProvider(CommonModuleInfoProvider, &CommonModuleInfo{
		Enabled: true,
		PackageInfo: &PackageInfo{
			Properties:      p.properties,
			PrimaryLicenses: primaryLicenses,
		},
	})
	ctx.SetProvider(PackageFilesInfoProvider, packageFilesInfo(ctx, p.publicSourceProperties))
	p.publicSourceProperties.checkDirs(ctx)
	writePackageComplianceRecord(ctx, primaryLicenses)
	ctx.FreeModuleAfterGenerateBuildActions()
}

// packageFilesInfo returns the licenses and the public source that the package declares for its
// files.
func packageFilesInfo(ctx blueprint.ModuleContext, publicSource packagePublicSourceProperties) PackageFilesInfo {
	var info PackageFilesInfo
	var licenses []LicenseInfo
	ctx.VisitDirectDepsProxy(func(dep blueprint.ModuleProxy) {
		if ctx.OtherModuleDependencyTag(dep) != licensesTag {
			return
		}
		if license, ok := blueprint.OtherModuleProvider(ctx, dep, LicenseInfoProvider); ok {
			licenses = append(licenses, license)
		}
	})
	info.License = mergeLicenseInfos(licenses)
	if source, ok := publicSourceDependency(ctx, "default_public_source"); ok {
		info.DefaultPublicSource = &source
		info.DefaultPublicSourceDirs = publicSource.Default_public_source_dirs
		if len(info.License.EffectiveLicenseKinds) == 0 {
			ctx.PropertyErrorf("default_public_source", "needs default_applicable_licenses for the files it covers")
		}
	}
	return info
}

func (p *packageModule) qualifiedModuleId(ctx BaseModuleContext) qualifiedModuleName {
	// Override to create a package id.
	return newPackageId(ctx.ModuleDir())
}

func PackageFactory() Module {
	module := &packageModule{}

	module.AddProperties(&module.properties, &module.publicSourceProperties)

	// The name is the relative path from build root to the directory containing this
	// module. Set that name at the earliest possible moment that information is available
	// which is in a LoadHook.
	AddLoadHook(module, func(ctx LoadHookContext) {
		module.nameProperties.Name = proptools.StringPtr("//" + ctx.ModuleDir())
	})

	// The default_visibility property needs to be checked and parsed by the visibility module during
	// its checking and parsing phases so make it the primary visibility property.
	setPrimaryVisibilityProperty(module, "default_visibility", &module.properties.Default_visibility)

	// The default_applicable_licenses property needs to be checked and parsed by the licenses module during
	// its checking and parsing phases so make it the primary licenses property.
	setPrimaryLicensesProperty(module, "default_applicable_licenses", &module.properties.Default_applicable_licenses)

	return module
}
