package httpapi

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/hibiken/asynq"
	"golang.org/x/crypto/hkdf"

	"github.com/siddharth/lifeos/backend/internal/modules/notifications"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

// fakeDevice is a browser's side of a push subscription: it holds the private key and auth
// secret, so the test can decrypt what the server sent (RFC 8291, aes128gcm).
type fakeDevice struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newFakeDevice(t *testing.T) *fakeDevice {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return &fakeDevice{key: key, auth: auth}
}

func (d *fakeDevice) keys() map[string]string {
	enc := base64.RawURLEncoding.EncodeToString
	return map[string]string{"p256dh": enc(d.key.PublicKey().Bytes()), "auth": enc(d.auth)}
}

func (d *fakeDevice) decrypt(t *testing.T, body []byte) []byte {
	t.Helper()
	// Header: salt(16) | record size(4) | key id length(1) | sender public key.
	salt, idLen := body[:16], int(body[20])
	senderPub, ciphertext := body[21:21+idLen], body[21+idLen:]
	sender, err := ecdh.P256().NewPublicKey(senderPub)
	if err != nil {
		t.Fatalf("sender key: %v", err)
	}
	shared, err := d.key.ECDH(sender)
	if err != nil {
		t.Fatal(err)
	}
	read := func(secret, salt []byte, info string, n int) []byte {
		out := make([]byte, n)
		if _, err := io.ReadFull(hkdf.New(sha256.New, secret, salt, []byte(info)), out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	ikm := read(shared, d.auth, "WebPush: info\x00"+string(d.key.PublicKey().Bytes())+string(senderPub), 32)
	cek := read(ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce := read(ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	// Strip padding: content, then a 0x02 delimiter, then zeros.
	if i := bytes.LastIndexByte(plain, 0x02); i >= 0 {
		plain = plain[:i]
	}
	return plain
}

type pushService struct {
	mu       sync.Mutex
	received map[string][][]byte // path -> bodies
	headers  []http.Header
}

func TestWebPush(t *testing.T) {
	ps := &pushService{received: map[string][][]byte{}}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		ps.mu.Lock()
		ps.received[r.URL.Path] = append(ps.received[r.URL.Path], b)
		ps.headers = append(ps.headers, r.Header.Clone())
		ps.mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/gone/") {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	host := strings.Split(strings.TrimPrefix(srv.URL, "https://"), ":")[0]

	api := newIntegrationAPI(t)
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	uid := api.register("push@example.com")

	// Off until the server has VAPID keys.
	if r := api.do("GET", "/api/v1/notifications/push", nil).data(); r["enabled"] != false {
		t.Errorf("push enabled without keys: %v", r)
	}
	api.notifications.SetPush(notifications.PushOptions{PublicKey: pub, PrivateKey: priv, Subject: "mailto:test@example.com",
		AllowedHosts: []string{host}, HTTPClient: srv.Client()})
	cfg := api.do("GET", "/api/v1/notifications/push", nil).data()
	if cfg["enabled"] != true || cfg["public_key"] != pub || cfg["devices"] != float64(0) {
		t.Fatalf("push config: %v", cfg)
	}

	phone, laptop := newFakeDevice(t), newFakeDevice(t)
	subscribe := func(endpoint string, d *fakeDevice) apiResponse {
		return api.do("POST", "/api/v1/notifications/push/subscriptions", map[string]any{"endpoint": endpoint, "keys": d.keys()})
	}
	// The server POSTs to the endpoint, so only real push services are accepted.
	for _, bad := range []string{"https://169.254.169.254/latest", "http://" + host + "/x", "https://evil.example/" + host, "https://user@" + host + "/x"} {
		if r := subscribe(bad, phone); r.status != 422 {
			t.Errorf("endpoint %q accepted: %d", bad, r.status)
		}
	}
	if r := subscribe(srv.URL+"/push/phone", phone); r.status != http.StatusNoContent {
		t.Fatalf("subscribe: %d %v", r.status, r.body)
	}
	subscribe(srv.URL+"/gone/laptop", laptop) // this device was uninstalled
	subscribe(srv.URL+"/push/phone", phone)   // re-subscribing the same device doesn't duplicate it
	if n := api.do("GET", "/api/v1/notifications/push", nil).data()["devices"]; n != float64(2) {
		t.Fatalf("devices = %v", n)
	}

	// A test notification goes to every device; the encrypted payload decrypts on the device.
	if r := api.do("POST", "/api/v1/notifications/test", nil); r.status != http.StatusAccepted {
		t.Fatalf("test notification: %d", r.status)
	}
	api.deliverPushes()
	phoneMsgs := ps.received["/push/phone"]
	if len(phoneMsgs) != 1 {
		t.Fatalf("phone got %d pushes", len(phoneMsgs))
	}
	var msg map[string]string
	if err := json.Unmarshal(phone.decrypt(t, phoneMsgs[0]), &msg); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if msg["title"] != "Test notification" || msg["url"] != "/settings/notifications" || !strings.Contains(msg["body"], "working") {
		t.Errorf("payload: %v", msg)
	}
	h := ps.headers[0]
	if h.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(h.Get("Authorization"), "vapid t=") || h.Get("TTL") == "" {
		t.Errorf("push headers: %v", h)
	}
	// The gone device was removed.
	if n := api.do("GET", "/api/v1/notifications/push", nil).data()["devices"]; n != float64(1) {
		t.Errorf("devices after 410 = %v", n)
	}

	// Push follows the per-kind preference: turning it off for task reminders stops pushes.
	prefs := api.do("GET", "/api/v1/notifications/preferences", nil).data()
	if ch := prefs["channels"].(map[string]any)["task_due"].(map[string]any); ch["push"] != true {
		t.Errorf("task_due push default: %v", ch)
	}
	api.do("PUT", "/api/v1/notifications/preferences", map[string]any{"channels": map[string]any{"task_due": map[string]any{"in_app": true, "email": false, "push": false}}})
	if err := api.notifications.Notify(context.Background(), notify.Notification{UserID: uid, Kind: notify.KindTaskDue, Title: "Pay rent", DedupeKey: "push-test-task"}); err != nil {
		t.Fatal(err)
	}
	api.deliverPushes()
	if n := len(ps.received["/push/phone"]); n != 1 {
		t.Errorf("push sent despite preference off: %d", n)
	}

	// Unsubscribing (e.g. on sign-out) stops delivery to that device; other users can't remove it.
	other := api.as()
	other.register("other-push@example.com")
	other.do("DELETE", "/api/v1/notifications/push/subscriptions", map[string]any{"endpoint": srv.URL + "/push/phone"})
	if n := api.do("GET", "/api/v1/notifications/push", nil).data()["devices"]; n != float64(1) {
		t.Errorf("another user removed the subscription")
	}
	if r := api.do("DELETE", "/api/v1/notifications/push/subscriptions", map[string]any{"endpoint": srv.URL + "/push/phone"}); r.status != http.StatusNoContent {
		t.Errorf("unsubscribe: %d", r.status)
	}
	if n := api.do("GET", "/api/v1/notifications/push", nil).data()["devices"]; n != float64(0) {
		t.Errorf("devices after unsubscribe = %v", n)
	}
}

// deliverPushes runs the queued push jobs the way the worker would.
func (a *testAPI) deliverPushes() {
	a.t.Helper()
	insp := asynq.NewInspector(a.redisOpt)
	defer insp.Close()
	tasks, _ := insp.ListPendingTasks("default")
	for _, ti := range tasks {
		if ti.Type != notifications.TypePush {
			continue
		}
		if err := a.notifications.HandlePush(context.Background(), asynq.NewTask(ti.Type, ti.Payload)); err != nil {
			a.t.Fatalf("push job: %v", err)
		}
		_ = insp.DeleteTask("default", ti.ID)
	}
}
