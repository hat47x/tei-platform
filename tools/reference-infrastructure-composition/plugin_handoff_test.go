package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
)

// Two logical plugins in the example Bundle use the same serve implementation.
// Each invoke starts a separate process. The host forwards only the returned
// Plan, not the producer's transport metadata or a locally recomputed plan.
func TestSelectedPluginsHandOffTheTypedPlan(t *testing.T) {
	const (
		targets    = "tei.infra.composition.targets"
		generators = "tei.infra.composition.generators"
	)
	invoke := func(t *testing.T, environment, plugin string, request serveRequest) envelope {
		t.Helper()
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		return runInvoke([]string{
			"-workspace", exampleWorkspace(), "-environment", environment,
			"-plugin", plugin, "-request", writeRequest(t, string(body)), "-workdir", moduleRoot(t),
		})
	}
	response := func(t *testing.T, env envelope, plugin, contract, operation string) json.RawMessage {
		t.Helper()
		if !env.OK {
			t.Fatalf("%s/%s refused: %+v", plugin, operation, env.Error)
		}
		inv, ok := env.Result.(invokeResult)
		if !ok || inv.Plugin != plugin || inv.Version != "1.0.0" || !inv.CapabilityEchoed || inv.Capability == nil ||
			inv.Capability.ProviderPluginID != plugin || inv.Capability.ProviderVersion != "1.0.0" ||
			inv.Capability.ContractID != contract || inv.Capability.Operation != operation {
			t.Fatalf("incorrect route for %s/%s: %+v", plugin, operation, env.Result)
		}
		var reply pluginResponse
		if err := json.Unmarshal(inv.Response, &reply); err != nil || !reply.OK || reply.Op != operation || len(reply.Result) == 0 {
			t.Fatalf("incorrect process reply for %s/%s: %s (%v)", plugin, operation, inv.Response, err)
		}
		return reply.Result
	}
	refusal := func(t *testing.T, env envelope, want string) {
		t.Helper()
		r, ok := env.Error.(*Refusal)
		if env.OK || env.Result != nil || !ok || r == nil || r.Code != want {
			t.Fatalf("want refusal %s and no result, got %+v", want, env)
		}
	}

	original := exampleFile(t, "sheets", "order-entry.sheet.json")
	var changed Sheet
	if err := json.Unmarshal(original, &changed); err != nil {
		t.Fatal(err)
	}
	webFound := false
	for i := range changed.Components {
		web := &changed.Components[i]
		if web.ID == "order_entry.web" {
			if webFound || web.Instances != 2 {
				t.Fatalf("example must declare one web component with two instances: %+v", changed.Components)
			}
			web.Instances = 5
			webFound = true
		}
	}
	if !webFound {
		t.Fatal("example does not declare order_entry.web")
	}
	modified, err := json.Marshal(changed)
	if err != nil {
		t.Fatal(err)
	}
	var baselineFingerprint string
	for _, tc := range []struct {
		name  string
		sheet []byte
		count int
	}{
		{"original", original, 2},
		{"only-web-count-changed", modified, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			planned := invoke(t, "development", targets, serveRequest{Op: "plan", Sheet: base64.StdEncoding.EncodeToString(tc.sheet)})
			var producer struct {
				Plan            json.RawMessage `json:"plan"`
				PlanFingerprint string          `json:"planFingerprint"`
			}
			if err := json.Unmarshal(response(t, planned, targets, "tei.tool.infrastructure-composition/target-profiles", "plan"), &producer); err != nil {
				t.Fatal(err)
			}
			var plan Plan
			if err := json.Unmarshal(producer.Plan, &plan); err != nil {
				t.Fatal(err)
			}
			if plan.Schema != "tei.infrastructure.composition-plan/v0" || plan.ID != "order_entry" ||
				plan.Source.SHA256 != fmt.Sprintf("sha256:%x", sha256.Sum256(tc.sheet)) || producer.PlanFingerprint == "" {
				t.Fatalf("producer did not bind its plan to the supplied sheet: %+v", plan.Source)
			}
			gen := serveRequest{Op: "generate", Plan: producer.Plan, Target: "aws", Generator: "cloudformation"}
			generated := invoke(t, "development", generators, gen)
			var consumer serveResult
			if err := json.Unmarshal(response(t, generated, generators, "tei.tool.infrastructure-composition/artifact-generation", "generate"), &consumer); err != nil {
				t.Fatal(err)
			}
			if consumer.Record.PlanFingerprint != producer.PlanFingerprint || consumer.Record.Target != "aws" || consumer.Record.Generator != "cloudformation" {
				t.Fatalf("generation not attributed to the forwarded plan: %+v", consumer.Record)
			}
			if len(consumer.Files) != 1 || len(consumer.Record.Files) != 1 {
				t.Fatalf("want one emitted file and one manifest entry: %+v", consumer.Record)
			}
			file := consumer.Files[0]
			if file.Path != "cloudformation/aws.template.json" || file.SHA256 != fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(file.Content))) ||
				consumer.Record.Files[0] != (RecordFile{Path: file.Path, SHA256: file.SHA256}) {
				t.Fatalf("record does not match the returned artifact: %+v", consumer.Record.Files)
			}
			var artifact struct {
				Resources map[string]struct {
					Type       string `json:"Type"`
					Properties struct {
						DesiredCount int `json:"DesiredCount"`
					} `json:"Properties"`
				} `json:"Resources"`
			}
			if err := json.Unmarshal([]byte(file.Content), &artifact); err != nil {
				t.Fatal(err)
			}
			web := artifact.Resources["OrderEntryWeb"]
			if web.Type != "AWS::ECS::Service" || web.Properties.DesiredCount != tc.count || artifact.Resources["OrderEntryBatch"].Properties.DesiredCount != 1 {
				t.Fatalf("web must have %d instances and batch must remain at 1: %+v", tc.count, artifact.Resources)
			}

			if tc.name == "original" {
				baselineFingerprint = producer.PlanFingerprint
				refusal(t, invoke(t, "minimal", generators, gen), "INVOKE_PLUGIN_NOT_SELECTED")
				refusal(t, invoke(t, "development", targets, gen), "CAPABILITY_OPERATION_NOT_PROJECTED")
				noPlan := gen
				noPlan.Plan = nil
				refusal(t, invoke(t, "development", generators, noPlan), "REQUEST_PLAN_MISSING")
				wrongSchema := gen
				wrongSchema.Plan = json.RawMessage(`{"schema":"tei.infrastructure.composition-plan/v999"}`)
				refusal(t, invoke(t, "development", generators, wrongSchema), "REQUEST_PLAN_SCHEMA_UNKNOWN")
				wrongTarget := gen
				wrongTarget.Target = "gcp"
				refusal(t, invoke(t, "development", generators, wrongTarget), "GENERATOR_TARGET_NOT_APPLICABLE")
			} else if producer.PlanFingerprint == baselineFingerprint {
				t.Fatal("changed instance count reused the original plan fingerprint")
			}
		})
	}
}
