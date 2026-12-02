package jenkins

import (
	"encoding/xml"
	"fmt"
)

// folderAzureADMatrixProperty is the folder property of the Entra ID (Azure
// AD) plugin's authorization matrix. Its content has the same shape as the
// Matrix Authorization Strategy plugin's AuthorizationMatrixProperty.
//
// It is not a field of folderProperties: the property stays in
// folderProperties.Other as raw XML, so a folder whose Entra ID permissions
// Terraform does not manage is written back byte for byte.
const folderAzureADMatrixProperty = "com.microsoft.jenkins.azuread.AzureAdAuthorizationMatrixFolderProperty"

// azureADSecurity returns the Entra ID authorization matrix configured on the
// folder, or nil when the folder has none.
func (p *folderProperties) azureADSecurity() (*folderSecurity, error) {
	for _, property := range p.Other {
		if property.XMLName.Local != folderAzureADMatrixProperty {
			continue
		}
		var security folderSecurity
		if err := xml.Unmarshal([]byte("<property>"+property.Raw+"</property>"), &security); err != nil {
			return nil, fmt.Errorf("could not parse %s: %w", folderAzureADMatrixProperty, err)
		}
		return &security, nil
	}
	return nil, nil
}

// setAzureADSecurity replaces the Entra ID authorization matrix with security,
// or removes the property when security is nil. A replaced property keeps its
// position and plugin attribute.
func (p *folderProperties) setAzureADSecurity(security *folderSecurity) error {
	index, plugin := -1, ""
	for i, property := range p.Other {
		if property.XMLName.Local == folderAzureADMatrixProperty {
			index, plugin = i, property.Plugin
			break
		}
	}

	if security == nil {
		if index >= 0 {
			p.Other = append(p.Other[:index], p.Other[index+1:]...)
		}
		return nil
	}

	raw, err := xml.Marshal(security)
	if err != nil {
		return fmt.Errorf("could not render %s: %w", folderAzureADMatrixProperty, err)
	}
	// xml.Marshal wraps the value in an element named after the type; the
	// property only carries what is inside it.
	var inner struct {
		Raw string `xml:",innerxml"`
	}
	if err := xml.Unmarshal(raw, &inner); err != nil {
		return fmt.Errorf("could not render %s: %w", folderAzureADMatrixProperty, err)
	}

	property := xmlRawProperty{
		XMLName: xml.Name{Local: folderAzureADMatrixProperty},
		Plugin:  plugin,
		Raw:     inner.Raw,
	}
	if index >= 0 {
		p.Other[index] = property
	} else {
		p.Other = append(p.Other, property)
	}
	return nil
}
