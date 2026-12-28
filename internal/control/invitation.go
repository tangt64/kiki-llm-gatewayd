package control

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

const InvitationPrefix = "join_v1."

type Invitation struct{ Gateway, Host, CA, Nonce string }

func (i Invitation) Encode() string {
	b, _ := json.Marshal(i)
	return InvitationPrefix + base64.RawURLEncoding.EncodeToString(b)
}
func ReadInvitation(s string) (i Invitation, ok bool) {
	if len(s) > 8192 || !strings.HasPrefix(s, InvitationPrefix) {
		return
	}
	b, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, InvitationPrefix))
	ok = e == nil && json.Unmarshal(b, &i) == nil && i.Host != "" && i.CA != "" && i.Nonce != "" && strings.HasPrefix(i.Gateway, "https://")
	return
}
