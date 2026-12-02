package jenkins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// mcpGuideTestServer stands in for the jenkins-mcp plugin's guide API. It
// answers like GuidesAction: JSON bodies, and a JSON 404 for a missing guide.
func mcpGuideTestServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body string)) *jenkinsAdapter {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		handler(w, r, string(body))
	}))
	t.Cleanup(srv.Close)
	client, err := newJenkinsClient(&Config{ServerURL: srv.URL, Username: "admin", Password: "token"})
	if err != nil {
		t.Fatalf("newJenkinsClient: %v", err)
	}
	return client
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func TestMCPGuideClient(t *testing.T) {
	ctx := context.Background()

	t.Run("get", func(t *testing.T) {
		client := mcpGuideTestServer(t, func(w http.ResponseWriter, r *http.Request, _ string) {
			if r.Method != http.MethodGet || r.URL.Path != "/mcp-guides/team-rules/json" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			writeJSON(w, http.StatusOK, `{"name":"team-rules","title":"Team rules","description":"How we work","order":20,"origin":"custom","uri":"jenkins-mcp://guides/team-rules","updatedAt":"2026-12-02T00:00:00Z","bytes":6,"content":"# Rules\n"}`)
		})
		got, err := client.GetMCPGuide(ctx, "team-rules")
		if err != nil {
			t.Fatalf("GetMCPGuide: %v", err)
		}
		want := mcpGuide{Name: "team-rules", Title: "Team rules", Description: "How we work", Order: 20, Origin: "custom", URI: "jenkins-mcp://guides/team-rules", Content: "# Rules\n"}
		if got == nil || *got != want {
			t.Errorf("GetMCPGuide = %+v, want %+v", got, want)
		}
	})

	t.Run("missing guide", func(t *testing.T) {
		client := mcpGuideTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
			writeJSON(w, http.StatusNotFound, `{"error":"No guide named gone."}`)
		})
		got, err := client.GetMCPGuide(ctx, "gone")
		if err != nil || got != nil {
			t.Errorf("GetMCPGuide = %v, %v; want nil, nil", got, err)
		}
	})

	t.Run("plugin not installed", func(t *testing.T) {
		client := mcpGuideTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "<html><body>Not Found</body></html>")
		})
		got, err := client.GetMCPGuide(ctx, "instructions")
		if !errors.Is(err, errMCPGuidesUnavailable) {
			t.Errorf("GetMCPGuide = %v, %v; want errMCPGuidesUnavailable, so a missing plugin is not read as a deleted guide", got, err)
		}
	})

	t.Run("put", func(t *testing.T) {
		title, order := "Team rules", int64(0)
		client := mcpGuideTestServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
			if r.Method != http.MethodPut || r.URL.Path != "/mcp-guides/team-rules/json" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
			}
			// The plugin refuses changes without Basic authentication.
			if user, pass, ok := r.BasicAuth(); !ok || user != "admin" || pass != "token" {
				t.Errorf("Basic auth = %q, %q, %v", user, pass, ok)
			}
			var got map[string]interface{}
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("body %q: %v", body, err)
			}
			// An omitted description must not be sent, or it would replace
			// the current one; a zero order must be sent.
			if _, ok := got["description"]; ok {
				t.Errorf("description sent: %q", body)
			}
			if got["title"] != title || got["order"] != float64(0) || got["content"] != "# Rules\n" {
				t.Errorf("body = %q", body)
			}
			writeJSON(w, http.StatusCreated, `{"name":"team-rules"}`)
		})
		if err := client.PutMCPGuide(ctx, "team-rules", mcpGuideInput{Title: &title, Order: &order, Content: "# Rules\n"}); err != nil {
			t.Fatalf("PutMCPGuide: %v", err)
		}
	})

	t.Run("put rejected", func(t *testing.T) {
		client := mcpGuideTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
			writeJSON(w, http.StatusForbidden, `{"error":"MCP/ManageGuides permission is required."}`)
		})
		err := client.PutMCPGuide(ctx, "team-rules", mcpGuideInput{Content: "x"})
		if err == nil || !strings.Contains(err.Error(), "MCP/ManageGuides permission is required.") {
			t.Errorf("PutMCPGuide = %v, want the plugin's message", err)
		}
		var status *statusError
		if !errors.As(err, &status) || status.StatusCode != http.StatusForbidden {
			t.Errorf("PutMCPGuide = %v, want a 403 statusError", err)
		}
	})

	t.Run("delete", func(t *testing.T) {
		var methods []string
		client := mcpGuideTestServer(t, func(w http.ResponseWriter, r *http.Request, _ string) {
			methods = append(methods, r.Method)
			if len(methods) == 1 {
				writeJSON(w, http.StatusOK, `{"deleted":"instructions","restored":{"name":"instructions","origin":"bundled"}}`)
				return
			}
			writeJSON(w, http.StatusNotFound, `{"error":"No custom guide named instructions."}`)
		})
		if err := client.DeleteMCPGuide(ctx, "instructions"); err != nil {
			t.Fatalf("DeleteMCPGuide: %v", err)
		}
		if err := client.DeleteMCPGuide(ctx, "instructions"); err != nil {
			t.Errorf("DeleteMCPGuide of a deleted guide = %v, want nil", err)
		}
		if strings.Join(methods, ",") != "DELETE,DELETE" {
			t.Errorf("methods = %v", methods)
		}
	})

	t.Run("invalid name", func(t *testing.T) {
		client := mcpGuideTestServer(t, func(http.ResponseWriter, *http.Request, string) {
			t.Error("a request was sent for an invalid name")
		})
		if _, err := client.GetMCPGuide(ctx, "../job"); err == nil {
			t.Error("GetMCPGuide accepted a name outside the plugin's rule")
		}
	})
}

func TestMCPGuideResource(t *testing.T) {
	ctx := context.Background()
	stored := func(origin string) *mcpGuide {
		return &mcpGuide{Name: "instructions", Title: "Instructions", Description: "d", Order: 0, Origin: origin, URI: "jenkins-mcp://guides/instructions", Content: "body\n"}
	}

	t.Run("a bundled guide alone is not the managed guide", func(t *testing.T) {
		r := &mcpGuideResource{resourceHelper: &resourceHelper{client: &mockJenkinsClient{
			mockGetMCPGuide: func(context.Context, string) (*mcpGuide, error) { return stored(mcpGuideOriginBundled), nil },
		}}}
		var diags diag.Diagnostics
		data := &mcpGuideResourceModel{Name: types.StringValue("instructions")}
		if r.populate(ctx, data, &diags) || diags.HasError() {
			t.Errorf("populate = true, %v; want false so Read drops the deleted override from state", diags)
		}
	})

	t.Run("omitted attributes are left to the plugin", func(t *testing.T) {
		var sent mcpGuideInput
		r := &mcpGuideResource{resourceHelper: &resourceHelper{client: &mockJenkinsClient{
			mockPutMCPGuide: func(_ context.Context, _ string, guide mcpGuideInput) error { sent = guide; return nil },
			mockGetMCPGuide: func(context.Context, string) (*mcpGuide, error) { return stored("overridden"), nil },
		}}}
		var diags diag.Diagnostics
		data := &mcpGuideResourceModel{
			Name:        types.StringValue("instructions"),
			Title:       types.StringUnknown(),
			Description: types.StringValue(""),
			Order:       types.Int64Unknown(),
			Content:     types.StringValue("body\n"),
		}
		if !r.saveAndRead(ctx, data, "Create", &diags) {
			t.Fatalf("saveAndRead: %v", diags)
		}
		if sent.Title != nil || sent.Order != nil {
			t.Errorf("sent title %v, order %v; want both omitted", sent.Title, sent.Order)
		}
		if sent.Description == nil || *sent.Description != "" {
			t.Errorf("sent description %v, want an explicit empty description", sent.Description)
		}
		if data.Title.ValueString() != "Instructions" || data.Origin.ValueString() != "overridden" || data.ID.ValueString() != "instructions" {
			t.Errorf("state = %+v, want the values Jenkins reports", data)
		}
	})
}

// createRequest builds a CreateRequest whose plan holds data.
func createRequest(t *testing.T, r *mcpGuideResource, data *mcpGuideResourceModel) fwresource.CreateRequest {
	t.Helper()
	ctx := context.Background()
	var sr fwresource.SchemaResponse
	r.Schema(ctx, fwresource.SchemaRequest{}, &sr)
	full := *data
	for _, v := range []*types.String{&full.ID, &full.Title, &full.Description, &full.Origin, &full.URI} {
		if v.IsNull() {
			*v = types.StringUnknown()
		}
	}
	if full.Order.IsNull() {
		full.Order = types.Int64Unknown()
	}
	req := fwresource.CreateRequest{}
	req.Plan.Schema = sr.Schema
	if d := req.Plan.Set(ctx, &full); d.HasError() {
		t.Fatalf("plan.Set: %v", d)
	}
	return req
}

func TestMCPGuideCreateRejectsExisting(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		origin  string
		wantErr bool
	}{
		{origin: "custom", wantErr: true},
		{origin: "overridden", wantErr: true},
		{origin: mcpGuideOriginBundled, wantErr: false},
	} {
		t.Run(tt.origin, func(t *testing.T) {
			put := false
			r := &mcpGuideResource{resourceHelper: &resourceHelper{client: &mockJenkinsClient{
				mockGetMCPGuide: func(context.Context, string) (*mcpGuide, error) {
					origin := tt.origin
					if put {
						origin = "overridden"
					}
					return &mcpGuide{Name: "instructions", Title: "Instructions", Origin: origin, URI: "jenkins-mcp://guides/instructions", Content: "x"}, nil
				},
				mockPutMCPGuide: func(context.Context, string, mcpGuideInput) error { put = true; return nil },
			}}}
			req := createRequest(t, r, &mcpGuideResourceModel{Name: types.StringValue("instructions"), Content: types.StringValue("x")})
			resp := fwresource.CreateResponse{State: tfsdk.State{Schema: req.Plan.Schema}}
			r.Create(ctx, req, &resp)
			if got := resp.Diagnostics.HasError(); got != tt.wantErr {
				t.Errorf("Create error = %v (%v), want %v", got, resp.Diagnostics, tt.wantErr)
			}
			if put == tt.wantErr {
				t.Errorf("PUT sent = %v, want %v", put, !tt.wantErr)
			}
		})
	}
}

func TestMCPGuideContentValidation(t *testing.T) {
	ctx := context.Background()
	var sr fwresource.SchemaResponse
	(&mcpGuideResource{}).Schema(ctx, fwresource.SchemaRequest{}, &sr)
	content, ok := sr.Schema.Attributes["content"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("content is %T", sr.Schema.Attributes["content"])
	}
	for _, tt := range []struct {
		value   string
		wantErr bool
	}{
		{value: "# Guide\n\nUse LF.\n"},
		{value: "", wantErr: true},
		{value: " \n\t", wantErr: true},
		{value: "# Guide\r\n", wantErr: true},
	} {
		var diags diag.Diagnostics
		for _, v := range content.Validators {
			resp := validator.StringResponse{}
			v.ValidateString(ctx, validator.StringRequest{Path: path.Root("content"), ConfigValue: types.StringValue(tt.value)}, &resp)
			diags.Append(resp.Diagnostics...)
		}
		if diags.HasError() != tt.wantErr {
			t.Errorf("content %q: error = %v (%v), want %v", tt.value, diags.HasError(), diags, tt.wantErr)
		}
	}
}

func TestAccJenkinsMCPGuide_basic(t *testing.T) {
	name := "tf-acc-" + acctest.RandStringFromCharSet(8, "abcdefghijklmnopqrstuvwxyz0123456789")
	resourceName := "jenkins_mcp_guide.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckMCPGuides(t) },
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy:             testAccCheckJenkinsMCPGuideDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "jenkins_mcp_guide" "test" {
  name    = %q
  content = "# Defaults\n"
}`, name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", name),
					resource.TestCheckResourceAttr(resourceName, "title", name),
					resource.TestCheckResourceAttr(resourceName, "description", ""),
					resource.TestCheckResourceAttr(resourceName, "order", "100"),
					resource.TestCheckResourceAttr(resourceName, "origin", "custom"),
					resource.TestCheckResourceAttr(resourceName, "uri", "jenkins-mcp://guides/"+name),
				),
			},
			{
				Config: testAccJenkinsMCPGuideConfig(name, "Team rules", "How the team uses Jenkins", 0, "# Rules\n\n- Keep builds green.\n"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "title", "Team rules"),
					resource.TestCheckResourceAttr(resourceName, "description", "How the team uses Jenkins"),
					resource.TestCheckResourceAttr(resourceName, "order", "0"),
					resource.TestCheckResourceAttr(resourceName, "content", "# Rules\n\n- Keep builds green.\n"),
				),
			},
			{
				// The same configuration again: refresh must agree with it.
				Config:   testAccJenkinsMCPGuideConfig(name, "Team rules", "How the team uses Jenkins", 0, "# Rules\n\n- Keep builds green.\n"),
				PlanOnly: true,
			},
			{
				// Omitting the optional attributes keeps what Jenkins holds.
				Config: fmt.Sprintf(`
resource "jenkins_mcp_guide" "test" {
  name    = %q
  content = "# Rules\n\nChanged.\n"
}`, name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "title", "Team rules"),
					resource.TestCheckResourceAttr(resourceName, "order", "0"),
					resource.TestCheckResourceAttr(resourceName, "content", "# Rules\n\nChanged.\n"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     name,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccJenkinsMCPGuide_overrideBundled overrides the bundled instructions
// guide and checks that destroying the resource brings it back.
func TestAccJenkinsMCPGuide_overrideBundled(t *testing.T) {
	resourceName := "jenkins_mcp_guide.instructions"
	var bundled *mcpGuide

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheckMCPGuides(t)
			var err error
			bundled, err = testAccClient.GetMCPGuide(context.Background(), "instructions")
			if err != nil || bundled == nil || bundled.Origin != mcpGuideOriginBundled {
				t.Skipf("the instructions guide is not the bundled one (%v, %v)", bundled, err)
			}
		},
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: func(*terraform.State) error {
			restored, err := testAccClient.GetMCPGuide(context.Background(), "instructions")
			if err != nil {
				return err
			}
			if restored == nil || restored.Origin != mcpGuideOriginBundled || restored.Content != bundled.Content {
				return fmt.Errorf("the bundled instructions guide was not restored: %+v", restored)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: `
resource "jenkins_mcp_guide" "instructions" {
  name    = "instructions"
  content = "Use this Jenkins through its MCP tools.\n"
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "origin", "overridden"),
					resource.TestCheckResourceAttrWith(resourceName, "title", func(v string) error {
						if v != bundled.Title {
							return fmt.Errorf("title = %q, want the bundled title %q", v, bundled.Title)
						}
						return nil
					}),
				),
			},
		},
	})
}

// testAccPreCheckMCPGuides skips the test when the Jenkins under test does not
// have the jenkins-mcp plugin, which is not published to the Jenkins update
// center.
func testAccPreCheckMCPGuides(t *testing.T) {
	testAccPreCheck(t)
	if _, err := testAccClient.GetMCPGuide(context.Background(), "instructions"); errors.Is(err, errMCPGuidesUnavailable) {
		t.Skip("the jenkins-mcp plugin is not installed in the Jenkins under test")
	}
}

func testAccJenkinsMCPGuideConfig(name, title, description string, order int, content string) string {
	return fmt.Sprintf(`
resource "jenkins_mcp_guide" "test" {
  name        = %q
  title       = %q
  description = %q
  order       = %d
  content     = %q
}`, name, title, description, order, content)
}

func testAccCheckJenkinsMCPGuideDestroy(s *terraform.State) error {
	ctx := context.Background()
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "jenkins_mcp_guide" {
			continue
		}
		guide, err := testAccClient.GetMCPGuide(ctx, rs.Primary.Attributes["name"])
		if err != nil {
			return err
		}
		if guide != nil && guide.Origin != mcpGuideOriginBundled {
			return fmt.Errorf("MCP guide %s still exists", rs.Primary.ID)
		}
	}
	return nil
}
