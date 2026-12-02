package jenkins

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	jenkins "github.com/bndr/gojenkins"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// folderAzureADXML is a folder as Jenkins stores it under the Entra ID
// matrix authorization strategy, with another property on each side of the
// matrix.
const folderAzureADXML = `<?xml version='1.1' encoding='UTF-8'?>
<com.cloudbees.hudson.plugins.folder.Folder plugin="cloudbees-folder@6.1012.v79a_86a_1ea_c1f">
  <description>d</description>
  <properties>
    <org.csanchez.jenkins.plugins.kubernetes.KubernetesFolderProperty plugin="kubernetes@4371.vb_33b_086d54a_1">
      <permittedClouds>
        <string>agents</string>
      </permittedClouds>
    </org.csanchez.jenkins.plugins.kubernetes.KubernetesFolderProperty>
    <com.microsoft.jenkins.azuread.AzureAdAuthorizationMatrixFolderProperty plugin="azure-ad@650.v1b_a_e1e0b_7b_8c">
      <inheritanceStrategy class="org.jenkinsci.plugins.matrixauth.inheritance.InheritParentStrategy"/>
      <permission>GROUP:hudson.model.Item.Read:DevOps Team (d2ec52ab-f8ec-463a-ba99-7561719b984b)</permission>
      <permission>GROUP:hudson.model.Item.Build:DevOps Team (d2ec52ab-f8ec-463a-ba99-7561719b984b)</permission>
    </com.microsoft.jenkins.azuread.AzureAdAuthorizationMatrixFolderProperty>
    <org.jenkinsci.plugins.configfiles.folder.FolderConfigFileProperty plugin="config-file-provider@1000.va_4d8ee4b_1d5b_">
      <configs class="sorted-set"/>
    </org.jenkinsci.plugins.configfiles.folder.FolderConfigFileProperty>
  </properties>
  <folderViews/>
  <healthMetrics/>
</com.cloudbees.hudson.plugins.folder.Folder>`

const (
	devopsRead  = "GROUP:hudson.model.Item.Read:DevOps Team (d2ec52ab-f8ec-463a-ba99-7561719b984b)"
	devopsBuild = "GROUP:hudson.model.Item.Build:DevOps Team (d2ec52ab-f8ec-463a-ba99-7561719b984b)"
)

func TestFolderAzureADSecurityXML(t *testing.T) {
	f, err := parseFolder(folderAzureADXML)
	if err != nil {
		t.Fatalf("parseFolder: %v", err)
	}
	if f.Properties.Security != nil {
		t.Fatalf("the Entra ID matrix was parsed as the matrix-auth property: %+v", f.Properties.Security)
	}

	got, err := f.Properties.azureADSecurity()
	if err != nil {
		t.Fatalf("azureADSecurity: %v", err)
	}
	if got == nil {
		t.Fatal("azureADSecurity returned nil for a folder with the property")
	}
	if got.InheritanceStrategy.Class != defaultFolderInheritanceStrategy {
		t.Errorf("inheritance strategy = %q, want %q", got.InheritanceStrategy.Class, defaultFolderInheritanceStrategy)
	}
	if want := []string{devopsRead, devopsBuild}; strings.Join(got.Permission, "|") != strings.Join(want, "|") {
		t.Errorf("permissions = %q, want %q", got.Permission, want)
	}

	t.Run("replace keeps position and plugin", func(t *testing.T) {
		f, _ := parseFolder(folderAzureADXML)
		replacement := &folderSecurity{
			InheritanceStrategy: folderPermissionInheritanceStrategy{Class: "org.jenkinsci.plugins.matrixauth.inheritance.NonInheritingStrategy"},
			Permission:          []string{"GROUP:hudson.model.Item.Read:9a1b6c0e-2f6d-4f1a-9c51-3f1e2c7d8b90"},
		}
		if err := f.Properties.setAzureADSecurity(replacement); err != nil {
			t.Fatalf("setAzureADSecurity: %v", err)
		}
		rendered, err := f.Render()
		if err != nil {
			t.Fatalf("Render: %v", err)
		}
		xml := string(rendered)
		kubernetes := strings.Index(xml, "KubernetesFolderProperty")
		azure := strings.Index(xml, `<com.microsoft.jenkins.azuread.AzureAdAuthorizationMatrixFolderProperty plugin="azure-ad@650.v1b_a_e1e0b_7b_8c">`)
		configFiles := strings.Index(xml, "FolderConfigFileProperty")
		if kubernetes < 0 || azure < 0 || configFiles < 0 || kubernetes >= azure || azure >= configFiles {
			t.Fatalf("properties moved or lost (kubernetes %d, azure-ad %d, config files %d):\n%s", kubernetes, azure, configFiles, xml)
		}
		if strings.Contains(xml, "DevOps Team") {
			t.Errorf("the previous permissions are still rendered:\n%s", xml)
		}

		reparsed, err := parseFolder(xml)
		if err != nil {
			t.Fatalf("parseFolder(rendered): %v", err)
		}
		got, err := reparsed.Properties.azureADSecurity()
		if err != nil || got == nil {
			t.Fatalf("azureADSecurity(rendered) = %v, %v", got, err)
		}
		if got.InheritanceStrategy.Class != replacement.InheritanceStrategy.Class || len(got.Permission) != 1 || got.Permission[0] != replacement.Permission[0] {
			t.Errorf("round trip = %+v, want %+v", got, replacement)
		}
	})

	t.Run("nil removes the property", func(t *testing.T) {
		f, _ := parseFolder(folderAzureADXML)
		if err := f.Properties.setAzureADSecurity(nil); err != nil {
			t.Fatalf("setAzureADSecurity: %v", err)
		}
		rendered, _ := f.Render()
		if strings.Contains(string(rendered), folderAzureADMatrixProperty) {
			t.Errorf("the property is still rendered:\n%s", rendered)
		}
		if !strings.Contains(string(rendered), "FolderConfigFileProperty") {
			t.Errorf("another property was removed:\n%s", rendered)
		}
	})

	t.Run("added to a folder without it", func(t *testing.T) {
		props := &folderProperties{}
		if got, err := props.azureADSecurity(); got != nil || err != nil {
			t.Fatalf("azureADSecurity on an empty folder = %v, %v", got, err)
		}
		if err := props.setAzureADSecurity(&folderSecurity{InheritanceStrategy: folderPermissionInheritanceStrategy{Class: defaultFolderInheritanceStrategy}}); err != nil {
			t.Fatalf("setAzureADSecurity: %v", err)
		}
		got, err := props.azureADSecurity()
		if err != nil || got == nil {
			t.Fatalf("azureADSecurity after adding = %v, %v", got, err)
		}
		if len(got.Permission) != 0 {
			t.Errorf("permissions = %q, want none", got.Permission)
		}
	})
}

// TestSetSecurity pins which authorization matrix property a plan writes,
// keeps or removes. The Entra ID matrix must survive every plan that has never
// selected it: folders created before the block had a type keep their
// permissions in Jenkins.
func TestSetSecurity(t *testing.T) {
	ctx := context.Background()
	none := types.SetValueMust(folderSecurityObjectType, []attr.Value{})
	null := types.SetNull(folderSecurityObjectType)
	matrix := func() types.Set {
		return types.SetValueMust(folderSecurityObjectType, []attr.Value{
			folderSecurityBlockValue(t, defaultFolderInheritanceStrategy, "hudson.model.Item.Read:alice"),
		})
	}
	azure := func(permissions ...string) types.Set {
		return types.SetValueMust(folderSecurityObjectType, []attr.Value{
			folderTypedSecurityBlockValue(t, folderSecurityTypeAzureAD, defaultFolderInheritanceStrategy, permissions...),
		})
	}
	legacy := types.SetValueMust(folderSecurityObjectType, []attr.Value{
		types.ObjectValueMust(folderSecurityObjectType.AttrTypes, map[string]attr.Value{
			"type":                 types.StringNull(),
			"inheritance_strategy": types.StringValue(defaultFolderInheritanceStrategy),
			"permissions":          types.SetValueMust(types.StringType, []attr.Value{types.StringValue("hudson.model.Item.Read:alice")}),
		}),
	})

	tests := []struct {
		name        string
		planned     types.Set
		prior       types.Set
		wantMatrix  bool
		wantAzureAD []string // nil: the property is absent
	}{
		{name: "no block keeps an unmanaged matrix", planned: none, prior: none, wantAzureAD: []string{devopsRead, devopsBuild}},
		{name: "create without a block keeps it", planned: none, prior: null, wantAzureAD: []string{devopsRead, devopsBuild}},
		{name: "matrix_auth keeps it", planned: matrix(), prior: none, wantMatrix: true, wantAzureAD: []string{devopsRead, devopsBuild}},
		{name: "a block stored without a type keeps it", planned: legacy, prior: legacy, wantMatrix: true, wantAzureAD: []string{devopsRead, devopsBuild}},
		{name: "azure_ad replaces it", planned: azure(devopsRead), prior: none, wantAzureAD: []string{devopsRead}},
		{name: "azure_ad removes the matrix-auth property", planned: azure(devopsRead), prior: matrix(), wantAzureAD: []string{devopsRead}},
		{name: "removing an azure_ad block removes it", planned: none, prior: azure(devopsRead), wantAzureAD: nil},
		{name: "switching to matrix_auth removes it", planned: matrix(), prior: azure(devopsRead), wantMatrix: true, wantAzureAD: nil},
		{name: "zero permissions keep an empty property", planned: azure(), prior: azure(devopsRead), wantAzureAD: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := parseFolder(folderAzureADXML)
			if err != nil {
				t.Fatalf("parseFolder: %v", err)
			}
			f.Properties.Security = &folderSecurity{InheritanceStrategy: folderPermissionInheritanceStrategy{Class: defaultFolderInheritanceStrategy}}

			var diags diag.Diagnostics
			setSecurity(ctx, &f.Properties, tt.planned, tt.prior, &diags)
			if diags.HasError() {
				t.Fatalf("setSecurity: %v", diags)
			}

			if got := f.Properties.Security != nil; got != tt.wantMatrix {
				t.Errorf("matrix-auth property present = %v, want %v", got, tt.wantMatrix)
			}
			got, err := f.Properties.azureADSecurity()
			if err != nil {
				t.Fatalf("azureADSecurity: %v", err)
			}
			if tt.wantAzureAD == nil {
				if got != nil {
					t.Errorf("Entra ID matrix = %+v, want it removed", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("Entra ID matrix removed, want %q", tt.wantAzureAD)
			}
			if strings.Join(got.Permission, "|") != strings.Join(tt.wantAzureAD, "|") {
				t.Errorf("Entra ID permissions = %q, want %q", got.Permission, tt.wantAzureAD)
			}
		})
	}
}

// TestFolderPopulateReportsAzureADOnlyWhenManaged pins the refresh side of the
// opt-in: an Entra ID matrix is reported, and its drift visible, only once
// state selects azure_ad. Reporting it to state without an azure_ad block
// would plan the removal of the permissions of every existing folder.
func TestFolderPopulateReportsAzureADOnlyWhenManaged(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name       string
		prior      types.Set
		wantBlocks int
	}{
		{name: "not managed", prior: types.SetValueMust(folderSecurityObjectType, []attr.Value{}), wantBlocks: 0},
		{name: "import", prior: types.SetNull(folderSecurityObjectType), wantBlocks: 0},
		{
			name: "managed",
			prior: types.SetValueMust(folderSecurityObjectType, []attr.Value{
				folderTypedSecurityBlockValue(t, folderSecurityTypeAzureAD, defaultFolderInheritanceStrategy, devopsRead),
			}),
			wantBlocks: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := covcLiveJob(t, "/job/f", folderAzureADXML)
			r := &folderResource{resourceHelper: &resourceHelper{client: &mockJenkinsClient{
				mockGetJob: func(context.Context, string, ...string) (*jenkins.Job, error) { return job, nil },
			}}}
			data := &folderResourceModel{
				Name:              types.StringValue("f"),
				Folder:            types.StringNull(),
				Security:          tt.prior,
				PipelineLibraries: types.ListNull(folderPipelineLibraryObjectType),
			}

			var diags diag.Diagnostics
			if ok := r.populate(ctx, data, &diags); !ok || diags.HasError() {
				t.Fatalf("populate failed: ok=%v diags=%v", ok, diags)
			}

			var blocks []folderSecurityBlockModel
			if d := data.Security.ElementsAs(ctx, &blocks, false); d.HasError() {
				t.Fatalf("reading security blocks: %v", d)
			}
			if len(blocks) != tt.wantBlocks {
				t.Fatalf("security blocks = %d, want %d (%v)", len(blocks), tt.wantBlocks, data.Security)
			}
			if tt.wantBlocks == 0 {
				return
			}
			if got := blocks[0].Type.ValueString(); got != folderSecurityTypeAzureAD {
				t.Errorf("type = %q, want %q", got, folderSecurityTypeAzureAD)
			}
			var permissions []string
			blocks[0].Permissions.ElementsAs(ctx, &permissions, false)
			if len(permissions) != 2 {
				t.Errorf("permissions = %q, want the two the server holds, so drift from the stored one is visible", permissions)
			}
		})
	}
}

// folderConfigServer serves a folder's config.xml and records what is posted
// back to it.
type folderConfigServer struct {
	mu     sync.Mutex
	config string
	posted []string
}

func newFolderConfigServer(t *testing.T, config string) (*folderConfigServer, *jenkins.Job) {
	t.Helper()
	s := &folderConfigServer{config: config}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/config.xml") {
			body, _ := io.ReadAll(r.Body)
			s.posted = append(s.posted, string(body))
			s.config = string(body)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/crumbIssuer/api/json") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(s.config))
	}))
	t.Cleanup(srv.Close)

	client, err := newJenkinsClient(&Config{ServerURL: srv.URL})
	if err != nil {
		t.Fatalf("newJenkinsClient: %v", err)
	}
	return s, &jenkins.Job{Jenkins: client.Jenkins, Base: "/job/f"}
}

// TestFolderUpdateKeepsUnmanagedAzureAD runs Update the way a provider upgrade
// first does: state written before the block had a type, a description change,
// and an Entra ID matrix kept in Jenkins. The matrix must reach Jenkins intact.
func TestFolderUpdateKeepsUnmanagedAzureAD(t *testing.T) {
	ctx := context.Background()
	server, job := newFolderConfigServer(t, folderAzureADXML)
	r := &folderResource{resourceHelper: &resourceHelper{client: &mockJenkinsClient{
		mockGetJob: func(context.Context, string, ...string) (*jenkins.Job, error) { return job, nil },
	}}}
	var sr resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sr)

	model := func(description string, security types.Set) *folderResourceModel {
		return &folderResourceModel{
			ID: types.StringValue("/job/f"), Name: types.StringValue("f"), Folder: types.StringValue(""),
			DisplayName: types.StringValue(""), Description: types.StringValue(description),
			Security:                  security,
			Template:                  types.StringUnknown(),
			PermittedKubernetesClouds: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("agents")}),
			PipelineLibraries:         types.ListNull(folderPipelineLibraryObjectType),
		}
	}
	empty := types.SetValueMust(folderSecurityObjectType, []attr.Value{})

	state := tfsdk.State{Schema: sr.Schema}
	plan := tfsdk.Plan{Schema: sr.Schema}
	config := tfsdk.Config{Schema: sr.Schema}
	if d := state.Set(ctx, model("d", empty)); d.HasError() {
		t.Fatalf("state.Set: %v", d)
	}
	if d := plan.Set(ctx, model("changed", empty)); d.HasError() {
		t.Fatalf("plan.Set: %v", d)
	}
	config.Raw = plan.Raw

	resp := resource.UpdateResponse{State: tfsdk.State{Schema: sr.Schema}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state, Config: config}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Update: %v", resp.Diagnostics)
	}

	if len(server.posted) != 1 {
		t.Fatalf("posted %d configurations, want 1", len(server.posted))
	}
	f, err := parseFolder(server.posted[0])
	if err != nil {
		t.Fatalf("parseFolder(posted): %v", err)
	}
	got, err := f.Properties.azureADSecurity()
	if err != nil || got == nil {
		t.Fatalf("the Entra ID matrix was not posted back: %v, %v\n%s", got, err, server.posted[0])
	}
	if len(got.Permission) != 2 {
		t.Errorf("posted permissions = %q, want both kept", got.Permission)
	}

	var security types.Set
	resp.State.GetAttribute(ctx, path.Root("security"), &security)
	if n := len(security.Elements()); n != 0 {
		t.Errorf("state security = %d blocks, want 0 so the next plan stays empty", n)
	}
}

// TestFolderModifyPlanWarnsBeforeReplacingAzureAD pins the warning a plan
// shows when it starts managing an Entra ID matrix whose entries differ.
func TestFolderModifyPlanWarnsBeforeReplacingAzureAD(t *testing.T) {
	ctx := context.Background()
	_, job := newFolderConfigServer(t, folderAzureADXML)
	r := &folderResource{resourceHelper: &resourceHelper{client: &mockJenkinsClient{
		mockGetJob: func(context.Context, string, ...string) (*jenkins.Job, error) { return job, nil },
	}}}
	var sr resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sr)

	model := func(security types.Set) *folderResourceModel {
		return &folderResourceModel{
			ID: types.StringValue("/job/f"), Name: types.StringValue("f"), Folder: types.StringValue(""),
			DisplayName: types.StringValue(""), Description: types.StringValue("d"),
			Security:                  security,
			Template:                  types.StringValue(folderAzureADXML),
			PermittedKubernetesClouds: types.SetValueMust(types.StringType, []attr.Value{}),
			PipelineLibraries:         types.ListNull(folderPipelineLibraryObjectType),
		}
	}
	azure := func(strategy string, permissions ...string) types.Set {
		return types.SetValueMust(folderSecurityObjectType, []attr.Value{
			folderTypedSecurityBlockValue(t, folderSecurityTypeAzureAD, strategy, permissions...),
		})
	}
	empty := types.SetValueMust(folderSecurityObjectType, []attr.Value{})

	tests := []struct {
		name    string
		prior   types.Set
		planned types.Set
		want    []string // substrings of the warning; nil: no warning
	}{
		{name: "adopting removes an entry", prior: empty, planned: azure(defaultFolderInheritanceStrategy, devopsRead), want: []string{devopsBuild}},
		{name: "adopting changes the strategy", prior: empty, planned: azure("org.jenkinsci.plugins.matrixauth.inheritance.NonInheritingStrategy", devopsRead, devopsBuild), want: []string{"NonInheritingStrategy"}},
		{name: "adopting the same entries", prior: empty, planned: azure(defaultFolderInheritanceStrategy, devopsBuild, devopsRead), want: nil},
		{name: "adding entries only", prior: empty, planned: azure(defaultFolderInheritanceStrategy, devopsRead, devopsBuild, "GROUP:hudson.model.Item.Cancel:ops"), want: nil},
		{name: "already managed", prior: azure(defaultFolderInheritanceStrategy, devopsRead, devopsBuild), planned: azure(defaultFolderInheritanceStrategy, devopsRead), want: nil},
		{name: "not selected", prior: empty, planned: empty, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := tfsdk.State{Schema: sr.Schema}
			plan := tfsdk.Plan{Schema: sr.Schema}
			if d := state.Set(ctx, model(tt.prior)); d.HasError() {
				t.Fatalf("state.Set: %v", d)
			}
			if d := plan.Set(ctx, model(tt.planned)); d.HasError() {
				t.Fatalf("plan.Set: %v", d)
			}

			resp := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: plan}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("ModifyPlan: %v", resp.Diagnostics)
			}
			warnings := resp.Diagnostics.Warnings()
			if tt.want == nil {
				if len(warnings) != 0 {
					t.Fatalf("warnings = %v, want none", warnings)
				}
				return
			}
			if len(warnings) != 1 {
				t.Fatalf("warnings = %v, want one", warnings)
			}
			for _, want := range tt.want {
				if !strings.Contains(warnings[0].Detail(), want) {
					t.Errorf("warning does not mention %q:\n%s", want, warnings[0].Detail())
				}
			}
			if strings.Contains(warnings[0].Detail(), "removed:\n  "+devopsRead) {
				t.Errorf("warning lists a kept entry as removed:\n%s", warnings[0].Detail())
			}
		})
	}
}
