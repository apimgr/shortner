package updater

type rollbackMetadata struct {
	Owner       string `json:"owner"`
	Group       string `json:"group"`
	PlatformACL string `json:"platform_acl,omitempty"`
	Mode        uint32 `json:"mode"`
}
