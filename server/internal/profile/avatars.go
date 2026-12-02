package profile

// DefaultAvatarID is used only when displaying accounts with a legacy or
// otherwise unrecognized avatar_id. Saving always requires a catalog ID.
const DefaultAvatarID = "quantum-scout"

type AvatarOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var systemAvatarCatalog = [...]AvatarOption{
	{ID: DefaultAvatarID, Name: "量子偵察貓"},
	{ID: "starlight-guide", Name: "星海領航貓"},
	{ID: "orbit-explorer", Name: "軌道探索貓"},
	{ID: "compass-keeper", Name: "羅盤守望貓"},
	{ID: "island-guardian", Name: "群島守護貓"},
	{ID: "nebula-observer", Name: "星雲觀測貓"},
}

func SystemAvatars() []AvatarOption {
	return append([]AvatarOption(nil), systemAvatarCatalog[:]...)
}

func IsSystemAvatar(id string) bool {
	for _, avatar := range systemAvatarCatalog {
		if avatar.ID == id {
			return true
		}
	}
	return false
}
