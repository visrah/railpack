package php

import (
	"testing"

	"github.com/railwayapp/railpack/core/generate"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestPhpProvider(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		isPhp     bool
		framework string
	}{
		{
			name:      "vanilla php with index.php",
			path:      "../../../examples/php-vanilla",
			isPhp:     true,
			framework: "",
		},
		{
			name:      "laravel project with composer.json",
			path:      "../../../examples/php-laravel-12-react",
			isPhp:     true,
			framework: "laravel",
		},
		{
			name:      "symfony project",
			path:      "../../../examples/php-symfony",
			isPhp:     true,
			framework: "symfony",
		},
		{
			name:      "non-php project",
			path:      "../../../examples/node-npm",
			isPhp:     false,
			framework: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := testingUtils.CreateGenerateContext(t, tt.path)
			provider := PhpProvider{}

			isPhp, err := provider.Detect(ctx)
			require.NoError(t, err)
			require.Equal(t, tt.isPhp, isPhp)

			require.Equal(t, tt.framework, provider.getFramework(ctx))
		})
	}
}

// PHP installs build and deploy apt packages on one image, so "..." is removed and the lists are merged.
func TestPhpCombinesBuildAndDeployAptPackages(t *testing.T) {
	ctx := testingUtils.CreateGenerateContext(t, "../../../examples/php-vanilla")
	ctx.Config.BuildAptPackages = []string{"...", "curl", "git"}
	ctx.Config.Deploy.AptPackages = []string{"...", "curl", "jq"}

	provider := PhpProvider{}
	require.NoError(t, provider.Initialize(ctx))
	require.NoError(t, provider.Plan(ctx))

	var packages []string
	for _, step := range ctx.Steps {
		imageStep, ok := step.(*generate.ImageStepBuilder)
		if !ok {
			continue
		}
		packages = imageStep.AptPackages
	}

	require.Equal(t, []string{"git", "zip", "unzip", "ca-certificates", "curl", "jq"}, packages)
}

func TestPhpSkipsExtensionsAlreadyInImage(t *testing.T) {
	ctx := testingUtils.CreateGenerateContext(t, "../../../examples/php-laravel-12-react")
	// the Laravel defaults and the example's pgsql connection request ctype, mbstring and others; only pdo_pgsql is missing from the base image

	provider := PhpProvider{}

	require.Equal(t, []string{"pdo_pgsql"}, provider.getPhpExtensions(ctx))
}

// config files change often, so they must not sit upstream of the slow extension and composer steps
func TestPhpAppliesConfigAfterComposer(t *testing.T) {
	ctx := testingUtils.CreateGenerateContext(t, "../../../examples/php-laravel-12-react")

	provider := PhpProvider{}
	require.NoError(t, provider.Initialize(ctx))
	require.NoError(t, provider.Plan(ctx))

	inputs := map[string]string{}
	for _, step := range ctx.Steps {
		command, ok := step.(*generate.CommandStepBuilder)
		if !ok || len(command.Inputs) == 0 {
			continue
		}
		inputs[command.Name()] = command.Inputs[0].Step
	}

	require.Equal(t, "extensions", inputs["install:composer"])
	require.Equal(t, "install:composer", inputs["prepare"])
}

func TestPhpInstallsNodeRuntimePackagesWithImagePackages(t *testing.T) {
	// a Laravel app with a package.json needs libatomic1 for Node in the final image
	ctx := testingUtils.CreateGenerateContext(t, "../../../examples/php-laravel-12-react")

	require.NoError(t, (&PhpProvider{}).Plan(ctx))

	require.Empty(t, ctx.Deploy.AptPackages)
	imageStep, ok := (*ctx.GetStepByName("packages:image")).(*generate.ImageStepBuilder)
	require.True(t, ok)
	require.Contains(t, imageStep.AptPackages, "libatomic1")
}

func TestPhpSetsIniDirBeforeInstallingExtensions(t *testing.T) {
	// ext-pdo_pgsql makes the example compile an extension, which writes its ini file under PHP_INI_DIR
	ctx := testingUtils.CreateGenerateContext(t, "../../../examples/php-laravel-12-react")

	require.NoError(t, (&PhpProvider{}).Plan(ctx))

	extensions, ok := (*ctx.GetStepByName("extensions")).(*generate.CommandStepBuilder)
	require.True(t, ok)
	require.Equal(t, "/usr/local/etc/php", extensions.Variables["PHP_INI_DIR"])
}

func TestPhpInstallsBothDatabaseDriversWithoutConnection(t *testing.T) {
	// a Laravel app with no pdo_* requirement and no DB_CONNECTION at build time
	ctx := testingUtils.CreateGenerateContext(t, "../../../examples/php-laravel-11-react")

	extensions := (&PhpProvider{}).getPhpExtensions(ctx)

	require.Contains(t, extensions, "pdo_mysql")
	require.Contains(t, extensions, "pdo_pgsql")
}
