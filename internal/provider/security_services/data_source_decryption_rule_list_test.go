package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/paloaltonetworks/scm-go/generated/security_services"
	models "github.com/paloaltonetworks/terraform-provider-scm/internal/models/security_services"
)

func TestDecryptionRuleListDataSourceReadToleratesMissingAction(t *testing.T) {
	const responseBody = `{
  "data": [
    {
      "id": "399c247f-57f9-4ef9-9cf1-7bde1aaaaaaa",
      "name": "default",
      "folder": "All",
      "log_setting": "Cortex Data Lake",
      "log_fail": true
    },
    {
      "id": "e420aed9-4088-4cf1-8e69-967daaaaaaaa",
      "name": "Web-Security-Default",
      "folder": "All",
      "log_setting": "Cortex Data Lake",
      "log_fail": true
    },
    {
      "id": "89ef57d3-5480-4bc4-a68e-dffa5aaaaaaa",
      "name": "hip-default",
      "folder": "All"
    },
    {
      "id": "52b543d6-6c66-491b-add7-6d91baaaaaaa",
      "name": "optional-default",
      "folder": "Shared",
      "log_setting": "Cortex Data Lake",
      "log_fail": true
    }
  ],
  "offset": 0,
  "total": 4,
  "limit": 200
}`

	var gotMethod, gotPath, gotPosition, gotFolder string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotPosition = r.URL.Query().Get("position")
		gotFolder = r.URL.Query().Get("folder")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(responseBody))
	}))
	defer server.Close()

	ctx := context.Background()
	cfg := security_services.NewConfiguration()
	cfg.Servers = security_services.ServerConfigurations{{URL: server.URL, Description: "test"}}
	cfg.HTTPClient = server.Client()
	client := WithDecryptionRuleCompat(security_services.NewAPIClient(cfg))

	dataSource := &DecryptionRuleListDataSource{}
	var schemaResp datasource.SchemaResponse
	dataSource.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", schemaResp.Diagnostics)
	}

	var configureResp datasource.ConfigureResponse
	dataSource.Configure(ctx, datasource.ConfigureRequest{
		ProviderData: map[string]interface{}{"security_services": client},
	}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatalf("configure diagnostics: %v", configureResp.Diagnostics)
	}

	rawType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	configValues := make(map[string]tftypes.Value, len(rawType.AttributeTypes))
	for name, attrType := range rawType.AttributeTypes {
		configValues[name] = tftypes.NewValue(attrType, nil)
	}
	configValues["position"] = tftypes.NewValue(tftypes.String, "pre")
	configValues["folder"] = tftypes.NewValue(tftypes.String, "Prisma Access")

	var resp datasource.ReadResponse
	resp.State = tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(rawType, nil),
	}
	dataSource.Read(ctx, datasource.ReadRequest{
		Config: tfsdk.Config{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(rawType, configValues),
		},
	}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	if gotMethod != http.MethodGet {
		t.Fatalf("expected GET request, got %q", gotMethod)
	}
	if gotPath != "/decryption-rules" {
		t.Fatalf("expected /decryption-rules path, got %q", gotPath)
	}
	if gotPosition != "pre" {
		t.Fatalf("expected position=pre, got %q", gotPosition)
	}
	if gotFolder != "Prisma Access" {
		t.Fatalf("expected folder=Prisma Access, got %q", gotFolder)
	}

	var state models.DecryptionRulesListModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("state diagnostics: %v", diags)
	}
	if len(state.Data) != 4 {
		t.Fatalf("expected 4 rules, got %d", len(state.Data))
	}
	if state.Total.ValueInt64() != 4 || state.Limit.ValueInt64() != 200 || state.Offset.ValueInt64() != 0 {
		t.Fatalf("unexpected pagination values: total=%d limit=%d offset=%d", state.Total.ValueInt64(), state.Limit.ValueInt64(), state.Offset.ValueInt64())
	}

	first := state.Data[0]
	if first.Name.ValueString() != "default" || first.Folder.ValueString() != "All" {
		t.Fatalf("unexpected first rule identity: name=%q folder=%q", first.Name.ValueString(), first.Folder.ValueString())
	}
	if first.Id.ValueString() != "399c247f-57f9-4ef9-9cf1-7bde1aaaaaaa" {
		t.Fatalf("unexpected first rule id: %q", first.Id.ValueString())
	}
	if first.LogSetting.ValueString() != "Cortex Data Lake" || !first.LogFail.ValueBool() {
		t.Fatalf("unexpected first rule log fields: log_setting=%q log_fail=%v", first.LogSetting.ValueString(), first.LogFail.ValueBool())
	}
	if !first.Action.IsNull() {
		t.Fatalf("expected absent action to map to null, got %q", first.Action.ValueString())
	}
	for field, value := range map[string]attr.Value{
		"category":        first.Category,
		"destination":     first.Destination,
		"from":            first.From,
		"service":         first.Service,
		"source":          first.Source,
		"source_user":     first.SourceUser,
		"to":              first.To,
		"description":     first.Description,
		"destination_hip": first.DestinationHip,
	} {
		if !value.IsNull() {
			t.Fatalf("expected absent %s to map to null", field)
		}
	}

	third := state.Data[2]
	if third.Name.ValueString() != "hip-default" || third.Id.ValueString() != "89ef57d3-5480-4bc4-a68e-dffa5aaaaaaa" {
		t.Fatalf("unexpected third rule: name=%q id=%q", third.Name.ValueString(), third.Id.ValueString())
	}
	if !third.LogFail.IsNull() || !third.LogSetting.IsNull() {
		t.Fatalf("expected absent optional log fields to be null, got log_fail=%v log_setting=%v", third.LogFail, third.LogSetting)
	}

	fourth := state.Data[3]
	if fourth.Folder.ValueString() != "Shared" {
		t.Fatalf("unexpected fourth rule folder: %q", fourth.Folder.ValueString())
	}
}

func TestWithDecryptionRuleCompatAllowsSingleRuleResponseWithMissingFields(t *testing.T) {
	const ruleID = "89ef57d3-5480-4bc4-a68e-dffa5aaaaaaa"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/decryption-rules/"+ruleID {
			t.Errorf("unexpected path %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"` + ruleID + `","name":"hip-default","folder":"All"}`))
	}))
	defer server.Close()

	ctx := context.Background()
	cfg := security_services.NewConfiguration()
	cfg.Servers = security_services.ServerConfigurations{{URL: server.URL, Description: "test"}}
	cfg.HTTPClient = server.Client()
	client := WithDecryptionRuleCompat(security_services.NewAPIClient(cfg))

	rule, _, err := client.DecryptionRulesAPI.GetDecryptionRulesByID(ctx, ruleID).Execute()
	if err != nil {
		t.Fatalf("unexpected error reading single decryption rule: %v", err)
	}
	if rule.GetName() != "hip-default" || rule.GetFolder() != "All" {
		t.Fatalf("unexpected rule: name=%q folder=%q", rule.GetName(), rule.GetFolder())
	}
	if rule.GetAction() != "" {
		t.Fatalf("expected absent action to remain empty in SDK model, got %q", rule.GetAction())
	}
}

func TestDecryptionRuleListDataSourceReadPreservesPresentAction(t *testing.T) {
	const responseBody = `{
  "data": [
    {
      "id": "11111111-1111-4111-8111-111111111111",
      "name": "decrypt-web",
      "folder": "All",
      "action": "no-decrypt",
      "category": ["business-and-economy"],
      "destination": ["any"],
      "from": ["any"],
      "service": ["any"],
      "source": ["any"],
      "source_user": ["any"],
      "to": ["any"]
    }
  ],
  "offset": 0,
  "total": 1,
  "limit": 200
}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(responseBody))
	}))
	defer server.Close()

	ctx := context.Background()
	cfg := security_services.NewConfiguration()
	cfg.Servers = security_services.ServerConfigurations{{URL: server.URL, Description: "test"}}
	cfg.HTTPClient = server.Client()
	client := WithDecryptionRuleCompat(security_services.NewAPIClient(cfg))

	dataSource := &DecryptionRuleListDataSource{}
	var schemaResp datasource.SchemaResponse
	dataSource.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", schemaResp.Diagnostics)
	}

	var configureResp datasource.ConfigureResponse
	dataSource.Configure(ctx, datasource.ConfigureRequest{
		ProviderData: map[string]interface{}{"security_services": client},
	}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatalf("configure diagnostics: %v", configureResp.Diagnostics)
	}

	rawType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	configValues := make(map[string]tftypes.Value, len(rawType.AttributeTypes))
	for name, attrType := range rawType.AttributeTypes {
		configValues[name] = tftypes.NewValue(attrType, nil)
	}
	configValues["position"] = tftypes.NewValue(tftypes.String, "pre")

	var resp datasource.ReadResponse
	resp.State = tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(rawType, nil),
	}
	dataSource.Read(ctx, datasource.ReadRequest{
		Config: tfsdk.Config{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(rawType, configValues),
		},
	}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var state models.DecryptionRulesListModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("state diagnostics: %v", diags)
	}
	if len(state.Data) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(state.Data))
	}
	rule := state.Data[0]
	if rule.Action.ValueString() != "no-decrypt" {
		t.Fatalf("expected action to be preserved, got %q", rule.Action.ValueString())
	}
	if len(rule.Category.Elements()) != 1 || len(rule.To.Elements()) != 1 {
		t.Fatalf("expected lists to be populated")
	}
}
