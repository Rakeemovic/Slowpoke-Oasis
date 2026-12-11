package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// I1-I3: any member marks a household pantry item out, which puts it on the
// household's default list; outsiders see nothing.
func TestPantryAPI(t *testing.T) {
	h := newTestHandler(t)
	_, bob := register(t, h, "bob")
	carolID, carol := register(t, h, "carol")
	_, dave := register(t, h, "dave")
	rec := doToken(t, h, http.MethodPost, "/households", bob, map[string]any{"name": "Flat"})
	household := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPost, "/households/"+household+"/members", bob, map[string]any{"username": "carol"})
	expectStatus(t, "add carol", rec.Code, http.StatusNoContent)
	base := "/households/" + household
	oil := createArticle(t, h, base+"/articles", bob, map[string]any{"name": "Oil", "dimension": "volume"})

	rec = doToken(t, h, http.MethodPut, base+"/pantry/"+oil, bob, nil)
	expectStatus(t, "add to pantry", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPut, base+"/pantry/unknown", bob, nil)
	expectStatus(t, "unknown article", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodPatch, base+"/pantry/"+oil, carol, map[string]any{"state": "empty"})
	expectStatus(t, "unknown state", rec.Code, http.StatusBadRequest)
	rec = doToken(t, h, http.MethodPatch, base+"/pantry/"+oil, carol, map[string]any{"state": "out"})
	expectStatus(t, "carol: out", rec.Code, http.StatusNoContent)

	rec = doToken(t, h, http.MethodGet, base+"/pantry", bob, nil)
	expectStatus(t, "pantry", rec.Code, http.StatusOK)
	var pantry []pantryItemResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &pantry); err != nil {
		t.Fatal(err)
	}
	if len(pantry) != 1 || pantry[0].ArticleName != "Oil" || pantry[0].State != "out" || pantry[0].UpdatedBy != carolID ||
		pantry[0].Quantity != nil {
		t.Errorf("pantry: %+v", pantry)
	}
	list := shoppingLists(t, h, base+"/shopping-lists", bob)[0].ID
	items := shoppingItems(t, h, base+"/shopping-lists/"+list+"/items", bob)
	if len(items) != 1 || len(items[0].Sources) != 1 || items[0].Sources[0].Kind != "pantry" {
		t.Errorf("default list: %+v", items)
	}

	rec = doToken(t, h, http.MethodGet, base+"/pantry", dave, nil)
	expectStatus(t, "outsider", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodDelete, base+"/pantry/"+oil, carol, nil)
	expectStatus(t, "remove", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodDelete, base+"/pantry/"+oil, carol, nil)
	expectStatus(t, "remove again", rec.Code, http.StatusNotFound)
}
