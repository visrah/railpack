package generate

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLowResourceProfileIsOffByDefault(t *testing.T) {
	ctx := CreateTestContext(t, "../../examples/node-npm")
	require.NoError(t, (&TestProvider{}).Plan(ctx))

	ctx.applyLowResourceProfile()

	build := ctx.GetStepByName("build")
	require.NotNil(t, build)
	require.Empty(t, (*build).(*CommandStepBuilder).Variables)
	require.NotContains(t, ctx.GetMiseStepBuilder().MiseSettings, "jobs")
}

func TestLowResourceProfileCapsParallelismWithoutOverridingExistingValues(t *testing.T) {
	ctx := CreateTestContext(t, "../../examples/node-npm")
	require.NoError(t, (&TestProvider{}).Plan(ctx))

	// MAKEFLAGS is already set on this step, so the profile must keep it
	ctx.Env.SetVariable("RAILPACK_LOW_RESOURCE", "1")
	build := (*ctx.GetStepByName("build")).(*CommandStepBuilder)
	build.AddEnvVars(map[string]string{"MAKEFLAGS": "-j4"})

	ctx.applyLowResourceProfile()

	require.Equal(t, "-j4", build.Variables["MAKEFLAGS"])
	require.Equal(t, "1", build.Variables["CARGO_BUILD_JOBS"])
	require.Equal(t, "-p=1", build.Variables["GOFLAGS"])
	require.Equal(t, 1, ctx.GetMiseStepBuilder().MiseSettings["jobs"])
}

func TestLowResourceProfileReachesGeneratedMiseConfig(t *testing.T) {
	ctx := CreateTestContext(t, "../../examples/node-npm")
	require.NoError(t, (&TestProvider{}).Plan(ctx))
	ctx.Env.SetVariable("RAILPACK_LOW_RESOURCE", "true")

	buildPlan, _, err := ctx.Generate()
	require.NoError(t, err)

	var asset string
	for _, step := range buildPlan.Steps {
		if step.Name == MisePackageStepName {
			asset = step.Assets["generated-mise-toml"]
		}
	}
	require.Contains(t, asset, "jobs = 1")
}
