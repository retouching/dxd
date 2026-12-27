package auth

import (
	"encoding/json"
	"testing"

	"github.com/go-webauthn/webauthn/webauthn"
)

func TestEncodeCredentialDropsTheAttestation(t *testing.T) {
	t.Parallel()
	credential := &webauthn.Credential{
		ID: []byte("id"), PublicKey: []byte("key"), Authenticator: webauthn.Authenticator{SignCount: 5},
		Attestation: webauthn.CredentialAttestation{ClientDataJSON: []byte("client"), AuthenticatorData: []byte("data"), Object: []byte("object")},
	}
	data, err := encodeCredential(credential)
	if err != nil {
		t.Fatal(err)
	}
	var got webauthn.Credential
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if string(got.ID) != "id" || string(got.PublicKey) != "key" || got.Authenticator.SignCount != 5 {
		t.Errorf("encodeCredential() = %s; want the ID, the key and the counter", data)
	}
	if stored := got.Attestation; stored.ClientDataJSON != nil || stored.AuthenticatorData != nil || stored.Object != nil {
		t.Errorf("encodeCredential() = %s; want no attestation", data)
	}
	if credential.Attestation.Object == nil {
		t.Error("encodeCredential() changed its argument")
	}
}
