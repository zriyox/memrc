package server

import (
	"crypto/rand"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/internal/teamapi"
)

func thing(kind string, repo teamapi.Repo, id string, data any) teamapi.Put {
	b, _ := json.Marshal(data)
	if id == "" {
		id = uuid.NewString()
	}
	return teamapi.Put{Item: teamapi.Item{ID: id, Repo: repo.ID, Kind: kind, Data: b}, Proof: repo.Proof}
}

func TestKeysOnlyComeLocked(t *testing.T) {
	tm := start(t, Options{})
	boss, ann, bob := tm.join("boss"), tm.join("ann"), tm.join("bob")
	ann.want(200, "PUT", "/v1/repos", shop)
	box := make([]byte, 60)
	rand.Read(box)
	box[0] = 0xff // never mistaken for words
	key := teamapi.Key{Name: "SMS", Group: "api", Envs: []string{"dev"}, Epoch: 1, Box: box}
	ann.want(200, "PUT", "/v1/items", thing("key", shop, "", key))
	ann.want(400, "PUT", "/v1/items", thing("key", teamapi.Repo{}, "", key)) // not for everyone
	bob.want(404, "PUT", "/v1/items", thing("key", teamapi.Repo{ID: shop.ID}, "", key))
	plain := key
	plain.Box = []byte("the password is correct horse battery staple")
	ann.want(400, "PUT", "/v1/items", thing("key", shop, "", plain))
	told := key
	told.Name = "SMS sk-" + "a1B2a1B2a1B2a1B2a1B2a1B2"
	ann.want(422, "PUT", "/v1/items", thing("key", shop, "", told))
	if got := boss.sync(teamapi.Repo{ID: shop.ID}); len(got.Items) != 1 {
		t.Errorf("%+v", got.Items)
	}
}

func TestMembersOnlySpeakForThemselves(t *testing.T) {
	tm := start(t, Options{})
	ann, bob := tm.join("ann"), tm.join("bob")
	me := teamapi.Person{Key: make([]byte, 32)}
	ann.want(200, "PUT", "/v1/items", thing("person", teamapi.Repo{}, ann.id, me))
	bob.want(400, "PUT", "/v1/items", thing("person", teamapi.Repo{}, ann.id, me))
	bob.want(400, "PUT", "/v1/items", thing("person", teamapi.Repo{}, "", me))
	bob.want(400, "PUT", "/v1/items", thing("person", teamapi.Repo{}, bob.id, teamapi.Person{Key: []byte("short")}))
}

func TestWhatHappenedToAKeyCannotBeChanged(t *testing.T) {
	tm := start(t, Options{})
	ann := tm.join("ann")
	ann.want(200, "PUT", "/v1/repos", shop)
	u := thing("use", shop, "", teamapi.Use{Name: "SMS", What: "used", Agent: "claude", Note: "sent a test"})
	ann.want(200, "PUT", "/v1/items", u)
	ann.want(200, "PUT", "/v1/items", u) // sent twice
	u.Item.Rev = 1
	ann.want(400, "PUT", "/v1/items", u)
	u.Item.Gone = true
	ann.want(400, "PUT", "/v1/items", u)
	u = thing("use", shop, u.Item.ID, teamapi.Use{Name: "SMS", What: "used", Agent: "claude", Note: "something else"})
	ann.want(409, "PUT", "/v1/items", u)
	ann.want(422, "PUT", "/v1/items", thing("use", shop, "", teamapi.Use{Name: "SMS", What: "used", Note: "sk-" + "a1B2a1B2a1B2a1B2a1B2a1B2"}))
	if got := ann.sync(shop); len(got.Items) != 1 {
		t.Errorf("%+v", got.Items)
	}
}
