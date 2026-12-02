package jenkins

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	accAzureADGroupRead  = "GROUP:hudson.model.Item.Read:Platform Team (3f2c1a90-6b7d-4e1f-a2c3-9d8e7f6a5b41)"
	accAzureADGroupBuild = "GROUP:hudson.model.Item.Build:3f2c1a90-6b7d-4e1f-a2c3-9d8e7f6a5b41"
)

func testAccJenkinsFolderAzureADConfig(name, strategy string, permissions ...string) string {
	quoted := make([]string, len(permissions))
	for i, p := range permissions {
		quoted[i] = fmt.Sprintf("%q", p)
	}
	return fmt.Sprintf(`
resource jenkins_folder foo {
  name = %q
  security {
    type                 = "azure_ad"
    inheritance_strategy = %q
    permissions          = [%s]
  }
}`, name, strategy, strings.Join(quoted, ", "))
}

// TestAccJenkinsFolder_azureADSecurity writes the Entra ID matrix, checks that
// Jenkins keeps it as the Entra ID plugin's property, and re-plans each step so
// refresh has to agree with the server.
func TestAccJenkinsFolder_azureADSecurity(t *testing.T) {
	name := "tf-acc-test-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	resourceName := "jenkins_folder.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy:             testAccCheckJenkinsFolderDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccJenkinsFolderAzureADConfig(name, defaultFolderInheritanceStrategy, accAzureADGroupRead, accAzureADGroupBuild),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "security.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "security.*", map[string]string{
						"type":                 folderSecurityTypeAzureAD,
						"inheritance_strategy": defaultFolderInheritanceStrategy,
						"permissions.#":        "2",
					}),
					testAccCheckJenkinsFolderHasPermission(resourceName, accAzureADGroupRead),
					testAccCheckJenkinsFolderHasPermission(resourceName, accAzureADGroupBuild),
					testAccCheckJenkinsFolderAzureAD(name, []string{accAzureADGroupRead, accAzureADGroupBuild}),
				),
			},
			{
				Config:   testAccJenkinsFolderAzureADConfig(name, defaultFolderInheritanceStrategy, accAzureADGroupRead, accAzureADGroupBuild),
				PlanOnly: true,
			},
			{
				// Zero permissions must be kept as an empty property, or the
				// block would be planned again on every run.
				Config: testAccJenkinsFolderAzureADConfig(name, "org.jenkinsci.plugins.matrixauth.inheritance.NonInheritingStrategy"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "security.*", map[string]string{
						"type":                 folderSecurityTypeAzureAD,
						"inheritance_strategy": "org.jenkinsci.plugins.matrixauth.inheritance.NonInheritingStrategy",
						"permissions.#":        "0",
					}),
					testAccCheckJenkinsFolderAzureAD(name, []string{}),
				),
			},
			{
				Config:   testAccJenkinsFolderAzureADConfig(name, "org.jenkinsci.plugins.matrixauth.inheritance.NonInheritingStrategy"),
				PlanOnly: true,
			},
			{
				// Removing the block removes the property Terraform managed.
				Config: fmt.Sprintf(`
resource jenkins_folder foo {
  name = %q
}`, name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "security.#", "0"),
					testAccCheckJenkinsFolderAzureAD(name, nil),
				),
			},
		},
	})
}

// TestAccJenkinsFolder_azureADSecurityUnmanaged checks that an Entra ID matrix
// set in Jenkins survives a configuration without an azure_ad block, from
// state written by the previous release onward.
func TestAccJenkinsFolder_azureADSecurityUnmanaged(t *testing.T) {
	name := "tf-acc-test-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	config := func(description string) string {
		return fmt.Sprintf(`
resource jenkins_folder foo {
  name        = %q
  description = %q
}`, name, description)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		CheckDestroy: testAccCheckJenkinsFolderDestroy,
		Steps: []resource.TestStep{
			{
				// The last release without the type attribute writes the state.
				ExternalProviders: map[string]resource.ExternalProvider{
					"jenkins": {VersionConstraint: "1.9.0", Source: "pubg/jenkins"},
				},
				Config: config("first"),
				// Someone sets the Entra ID matrix in Jenkins.
				Check: testAccSetJenkinsFolderAzureAD(name, accAzureADGroupRead),
			},
			{
				ProtoV6ProviderFactories: testAccProviders,
				Config:                   config("first"),
				PlanOnly:                 true,
			},
			{
				ProtoV6ProviderFactories: testAccProviders,
				Config:                   config("second"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("jenkins_folder.foo", "description", "second"),
					resource.TestCheckResourceAttr("jenkins_folder.foo", "security.#", "0"),
					testAccCheckJenkinsFolderAzureAD(name, []string{accAzureADGroupRead}),
				),
			},
			{
				// Adopting the matrix replaces the entries Jenkins holds.
				ProtoV6ProviderFactories: testAccProviders,
				Config:                   testAccJenkinsFolderAzureADConfig(name, defaultFolderInheritanceStrategy, accAzureADGroupBuild),
				Check:                    testAccCheckJenkinsFolderAzureAD(name, []string{accAzureADGroupBuild}),
			},
		},
	})
}

// testAccJenkinsFolderAzureAD reads the folder's config.xml from Jenkins and
// compares its Entra ID matrix with want; nil means the property is absent.
// It also checks that the matrix-auth property is never written alongside.
func testAccCheckJenkinsFolderAzureAD(name string, want []string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f, err := testAccReadFolder(name)
		if err != nil {
			return err
		}
		if f.Properties.Security != nil {
			return fmt.Errorf("folder %s has a matrix-auth property: %+v", name, f.Properties.Security)
		}
		got, err := f.Properties.azureADSecurity()
		if err != nil {
			return err
		}
		if want == nil {
			if got != nil {
				return fmt.Errorf("folder %s still has an Entra ID matrix: %+v", name, got)
			}
			return nil
		}
		if got == nil {
			return fmt.Errorf("folder %s has no Entra ID matrix, want %q", name, want)
		}
		gotSet := map[string]bool{}
		for _, p := range got.Permission {
			gotSet[p] = true
		}
		if len(gotSet) != len(want) {
			return fmt.Errorf("folder %s Entra ID permissions = %q, want %q", name, got.Permission, want)
		}
		for _, p := range want {
			if !gotSet[p] {
				return fmt.Errorf("folder %s Entra ID permissions = %q, want %q", name, got.Permission, want)
			}
		}
		return nil
	}
}

// testAccSetJenkinsFolderAzureAD sets the folder's Entra ID matrix directly in
// Jenkins, as a change made outside Terraform.
func testAccSetJenkinsFolderAzureAD(name string, permissions ...string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		ctx := context.Background()
		job, err := testAccClient.GetJob(ctx, name)
		if err != nil {
			return err
		}
		f, err := testAccReadFolder(name)
		if err != nil {
			return err
		}
		if err := f.Properties.setAzureADSecurity(&folderSecurity{
			InheritanceStrategy: folderPermissionInheritanceStrategy{Class: defaultFolderInheritanceStrategy},
			Permission:          permissions,
		}); err != nil {
			return err
		}
		xml, err := f.Render()
		if err != nil {
			return err
		}
		if err := job.UpdateConfig(ctx, string(xml)); err != nil {
			return err
		}
		return testAccCheckJenkinsFolderAzureAD(name, permissions)(nil)
	}
}

func testAccReadFolder(name string) (*folder, error) {
	ctx := context.Background()
	job, err := testAccClient.GetJob(ctx, name)
	if err != nil {
		return nil, err
	}
	config, err := job.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	return parseFolder(config)
}

// TestAccJenkinsFolder_securityTypeSwitch moves a folder's permissions from the
// Entra ID matrix to the matrix-auth property, with the type spelled out.
func TestAccJenkinsFolder_securityTypeSwitch(t *testing.T) {
	name := "tf-acc-test-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	matrixAuth := fmt.Sprintf(`
resource jenkins_folder foo {
  name = %q
  security {
    type        = "matrix_auth"
    permissions = ["hudson.model.Item.Discover:anonymous"]
  }
}`, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy:             testAccCheckJenkinsFolderDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccJenkinsFolderAzureADConfig(name, defaultFolderInheritanceStrategy, accAzureADGroupRead),
				Check:  testAccCheckJenkinsFolderAzureAD(name, []string{accAzureADGroupRead}),
			},
			{
				Config: matrixAuth,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("jenkins_folder.foo", "security.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs("jenkins_folder.foo", "security.*", map[string]string{
						"type":          folderSecurityTypeMatrixAuth,
						"permissions.#": "1",
					}),
					func(*terraform.State) error {
						f, err := testAccReadFolder(name)
						if err != nil {
							return err
						}
						if azureAD, _ := f.Properties.azureADSecurity(); azureAD != nil {
							return fmt.Errorf("the Entra ID matrix is still on the folder: %+v", azureAD)
						}
						if f.Properties.Security == nil || len(f.Properties.Security.Permission) != 1 {
							return fmt.Errorf("matrix-auth property = %+v, want one permission", f.Properties.Security)
						}
						return nil
					},
				),
			},
			{
				Config:   matrixAuth,
				PlanOnly: true,
			},
		},
	})
}
