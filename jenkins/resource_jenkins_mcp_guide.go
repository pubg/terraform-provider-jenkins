package jenkins

import (
	"context"
	"math"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type mcpGuideResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Title       types.String `tfsdk:"title"`
	Description types.String `tfsdk:"description"`
	Order       types.Int64  `tfsdk:"order"`
	Content     types.String `tfsdk:"content"`
	Origin      types.String `tfsdk:"origin"`
	URI         types.String `tfsdk:"uri"`
}

type mcpGuideResource struct {
	*resourceHelper
}

var _ resource.ResourceWithConfigure = &mcpGuideResource{}
var _ resource.ResourceWithImportState = &mcpGuideResource{}

func newMCPGuideResource() resource.Resource {
	return &mcpGuideResource{resourceHelper: newResourceHelper()}
}

func (r *mcpGuideResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mcp_guide"
}

func (r *mcpGuideResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a usage guide of the `jenkins-mcp` plugin, which serves Jenkins as an MCP server. " +
			"The server sends the `instructions` guide to MCP clients as its instructions and lists the other guides, which clients read as resources (`jenkins-mcp://guides/<name>`), prompts or with the `guide_read` tool.\n\n" +
			"A guide whose name matches one that ships with the plugin overrides it; destroying the resource brings the bundled guide back. " +
			"Changing guides requires the `MCP/ManageGuides` permission and Basic authentication, which the provider's `username` and `password` supply. " +
			"Import a guide by its name.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The guide name.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The guide name: lowercase letters, digits and `-`, starting with a letter or digit, up to 63 characters. `instructions` is the guide sent to MCP clients as the server's instructions. Changing it forces replacement.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(mcpGuideNamePattern, "must use lowercase letters, digits and '-', start with a letter or digit, and be at most 63 characters"),
				},
			},
			"title": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The title shown in Jenkins and to MCP clients, up to 200 characters. Omit it to keep the current title; a new guide is titled with its name, and an override of a bundled guide with the bundled title.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must not be empty; omit the attribute to use the default title"),
				},
			},
			"description": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The summary MCP clients see in the guide list, up to 1000 characters. Omit it to keep the current description; a new guide has none, and an override of a bundled guide has the bundled description.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"order": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The position in the guide list: guides are listed by `order`, then by name. Omit it to keep the current order; a new guide has `100`, and an override of a bundled guide the bundled order.",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Int64{
					int64validator.Between(math.MinInt32, math.MaxInt32),
				},
			},
			"content": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The guide in Markdown, up to 256 KiB, with LF line endings. Jenkins stores CRLF as LF, so content with carriage returns is rejected rather than shown as a change on every plan.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must not be empty"),
					stringvalidator.RegexMatches(regexp.MustCompile(`^[^\r]*$`), "must use LF line endings; convert CRLF with replace(content, \"\\r\\n\", \"\\n\")"),
				},
			},
			"origin": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`custom` for a guide added in Jenkins, or `overridden` for one that overrides a guide shipped with the plugin.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"uri": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The MCP resource URI of the guide, `jenkins-mcp://guides/<name>`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *mcpGuideResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "mcpGuideResource.Create")
	var data mcpGuideResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	existing, err := r.client.GetMCPGuide(ctx, data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Resource", "Could not check for an existing MCP guide.\n\nError: "+err.Error())
		return
	}
	if existing != nil && existing.Origin != mcpGuideOriginBundled {
		resp.Diagnostics.AddError("MCP Guide Already Exists", "Jenkins already has an MCP guide named "+data.Name.ValueString()+" ("+existing.Origin+"). Import it instead of overwriting it.")
		return
	}

	if !r.saveAndRead(ctx, &data, "Create", &resp.Diagnostics) {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *mcpGuideResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "mcpGuideResource.Read")
	var data mcpGuideResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.populate(ctx, &data, &resp.Diagnostics) {
		if !resp.Diagnostics.HasError() {
			resp.State.RemoveResource(ctx)
		}
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *mcpGuideResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "mcpGuideResource.Update")
	var data mcpGuideResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.saveAndRead(ctx, &data, "Update", &resp.Diagnostics) {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *mcpGuideResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "mcpGuideResource.Delete")
	var data mcpGuideResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteMCPGuide(ctx, data.Name.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to Delete Resource", err.Error())
	}
}

func (r *mcpGuideResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !mcpGuideNamePattern.MatchString(req.ID) {
		resp.Diagnostics.AddError("Invalid Import ID", "Import an MCP guide by its name: lowercase letters, digits and '-', up to 63 characters.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), req.ID)...)
}

// saveAndRead writes the planned guide and reads it back. An attribute left
// unknown in the plan (omitted on create) is not sent, so the plugin supplies
// its value.
func (r *mcpGuideResource) saveAndRead(ctx context.Context, data *mcpGuideResourceModel, action string, diags *diag.Diagnostics) bool {
	input := mcpGuideInput{Content: data.Content.ValueString()}
	if !data.Title.IsNull() && !data.Title.IsUnknown() {
		input.Title = data.Title.ValueStringPointer()
	}
	if !data.Description.IsNull() && !data.Description.IsUnknown() {
		input.Description = data.Description.ValueStringPointer()
	}
	if !data.Order.IsNull() && !data.Order.IsUnknown() {
		input.Order = data.Order.ValueInt64Pointer()
	}

	if err := r.client.PutMCPGuide(ctx, data.Name.ValueString(), input); err != nil {
		diags.AddError("Unable to "+action+" Resource", "Jenkins rejected the MCP guide "+data.Name.ValueString()+".\n\nError: "+err.Error())
		return false
	}
	if !r.populate(ctx, data, diags) && !diags.HasError() {
		diags.AddError("Unable to Read Resource", "The MCP guide "+data.Name.ValueString()+" was saved but could not be read back.")
		return false
	}
	return !diags.HasError()
}

// populate fills data from the guide Jenkins holds. It returns false without an
// error when Jenkins has no guide of that name added in Jenkins: a bundled
// guide alone means the managed guide was deleted.
func (r *mcpGuideResource) populate(ctx context.Context, data *mcpGuideResourceModel, diags *diag.Diagnostics) bool {
	guide, err := r.client.GetMCPGuide(ctx, data.Name.ValueString())
	if err != nil {
		diags.AddError("Unable to Refresh Resource", "Could not read MCP guide "+data.Name.ValueString()+".\n\nError: "+err.Error())
		return false
	}
	if guide == nil || guide.Origin == mcpGuideOriginBundled {
		return false
	}

	data.ID = types.StringValue(guide.Name)
	data.Name = types.StringValue(guide.Name)
	data.Title = types.StringValue(guide.Title)
	data.Description = types.StringValue(guide.Description)
	data.Order = types.Int64Value(guide.Order)
	data.Content = types.StringValue(guide.Content)
	data.Origin = types.StringValue(guide.Origin)
	data.URI = types.StringValue(guide.URI)
	return true
}
