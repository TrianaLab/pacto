package cli

import (
	"os"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// sourceAnnotation declares what a command reads (product review #706, C6):
// a fleet, a cluster or a registry, or none under a parent that reads one.
// A command inherits its parent's. The root's requireSource refuses
// NoSource at once when none is configured, so no reader answers from
// nothing or waits on a cluster that is not there.
const (
	sourceAnnotation     = "pacto.source"
	sourceAltAnnotation  = "pacto.source.or"
	sourceWhenAnnotation = "pacto.source.when"

	sourceFleet    = "fleet"
	sourceCluster  = "cluster"
	sourceRegistry = "registry"
	sourceNone     = "none"
)

// clusterProbeTimeout bounds the discovery call that says a configured
// cluster answers.
const clusterProbeTimeout = 2 * time.Second

// readsSource declares that cmd reads kind; alternatives are the flags, or
// $ENV variables, that name the source in its place.
func readsSource(cmd *cobra.Command, kind string, alternatives ...string) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[sourceAnnotation] = kind
	cmd.Annotations[sourceAltAnnotation] = strings.Join(alternatives, ",")
	return cmd
}

// readsSourceWhen declares that cmd reads kind only in the mode one of
// flags selects, and with no flags that it reads kind when one is
// configured and answers without it otherwise: requireSource refuses it
// only in that mode.
func readsSourceWhen(cmd *cobra.Command, kind string, flags ...string) *cobra.Command {
	readsSource(cmd, kind)
	cmd.Annotations[sourceWhenAnnotation] = strings.Join(flags, ",")
	return cmd
}

// sourceOf is what cmd reads, its alternatives and, for a source read in
// one mode only, the flags that select it (conditional true): its own
// declaration or its nearest ancestor's; "" when none declares one.
func sourceOf(cmd *cobra.Command) (kind string, alternatives, when []string, conditional bool) {
	split := func(s string) []string { return strings.FieldsFunc(s, func(r rune) bool { return r == ',' }) }
	for c := cmd; c != nil; c = c.Parent() {
		if kind, ok := c.Annotations[sourceAnnotation]; ok {
			w, conditional := c.Annotations[sourceWhenAnnotation]
			return kind, split(c.Annotations[sourceAltAnnotation]), split(w), conditional
		}
	}
	return "", nil, nil, false
}

// requireSource refuses NoSource when cmd reads a source and none is
// configured: for a fleet, no --local folder holding a pacto.yaml and no
// other source flag (requireFleetSource); for a cluster, no kube context,
// and ClusterUnreachable when its API server does not answer within
// clusterProbeTimeout; for a registry, no --registry. A changed
// alternative flag or a set alternative variable names the source too.
// A merged command's flags that select its old behaviour (mergedOld) make
// the old command's declaration the one judged, and the next step its
// new call, so pacto <old> and pacto <new> <Flags> read one source.
func requireSource(cmd *cobra.Command, d deps) error {
	decl, path := cmd, cmd.CommandPath()
	if old, m := mergedOld(cmd); old != nil {
		decl, path = old, mergeCall(m)
	}
	kind, alternatives, when, conditional := sourceOf(decl)
	if conditional && !slices.ContainsFunc(when, func(n string) bool { f := cmd.Flags().Lookup(n); return f != nil && f.Changed }) {
		return nil
	}
	for _, alt := range alternatives {
		if env, ok := strings.CutPrefix(alt, "$"); ok && os.Getenv(env) != "" {
			return nil
		}
		if f := cmd.Flags().Lookup(alt); f != nil && f.Changed && f.Value.String() != "" {
			return nil
		}
	}
	switch kind {
	case sourceFleet:
		return requireFleetSource(cmd, path)
	case sourceRegistry:
		if f := cmd.Flags().Lookup("registry"); f != nil && f.Value.String() != "" {
			return nil
		}
		return refusal.New(refusal.NoSource, "--registry", "No source is configured: this command reads a registry, and no --registry is set.").
			WithCLI(path + " --registry " + refusal.RegistryPlaceholder)
	case sourceCluster:
		if d.newDynamic == nil {
			return nil
		}
		if _, err := d.newDynamic(); err != nil {
			return refusal.New(refusal.NoSource, "kubeconfig", "No source is configured: this command reads a cluster, and no kubeconfig context names one ("+err.Error()+").").
				WithCLI(ClusterContextNext)
		}
		if d.clusterConfig == nil || d.served == nil {
			return nil
		}
		cfg, err := d.clusterConfig()
		if err != nil {
			return nil // the client above was built some other way: it answers in the command
		}
		probe := *cfg
		probe.Timeout = clusterProbeTimeout
		if _, err := d.served(&probe, "v1"); err != nil {
			return refusal.New(refusal.ClusterUnreachable, "kubeconfig", "The current kubeconfig context names a cluster whose API server did not answer within "+clusterProbeTimeout.String()+".").
				WithCLI(ClusterContextNext)
		}
	}
	return nil
}

// runSiteAnnotation is where a command's own RunE is written, file:line,
// kept before a wrapper replaces it: TestSourceReadersDeclareTheirSource
// reads the code a command runs, not the wrapper's.
const runSiteAnnotation = "pacto.run-site"

// keepRunSite records cmd's RunE site, once, before it is wrapped.
func keepRunSite(cmd *cobra.Command) {
	if cmd.RunE == nil || cmd.Annotations[runSiteAnnotation] != "" {
		return
	}
	pc := reflect.ValueOf(cmd.RunE).Pointer()
	file, line := runtime.FuncForPC(pc).FileLine(pc)
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[runSiteAnnotation] = file + ":" + strconv.Itoa(line)
}
