package ops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ValidatorStack/solana-vigil/internal/rpc"
)

const (
	targetVote   = "VoteTarget1111111111111111111111111111111111"
	targetNode   = "NodeTarget1111111111111111111111111111111111"
	decoyVote    = "VoteDecoy11111111111111111111111111111111111"
	decoyNode    = "NodeDecoy111111111111111111111111111111111111"
	absentVote   = "VoteAbsent1111111111111111111111111111111111"
	absentNode   = "NodeAbsent1111111111111111111111111111111111"
	epochInfoRPC = `{"absoluteSlot":1000,"blockHeight":900,"epoch":7,"slotIndex":40,"slotsInEpoch":432000}`
)

func dutiesServer(t *testing.T, byIdentity string, record func(method string, params json.RawMessage)) *rpc.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if record != nil {
			record(req.Method, req.Params)
		}
		var result string
		switch req.Method {
		case "getEpochInfo":
			result = epochInfoRPC
		case "getVoteAccounts":
			result = `{"current":[{"votePubkey":"` + targetVote + `","nodePubkey":"` + targetNode + `","activatedStake":1,"commission":5,"epochVoteAccount":true,"lastVote":1},` +
				`{"votePubkey":"` + decoyVote + `","nodePubkey":"` + decoyNode + `","activatedStake":1,"commission":5,"epochVoteAccount":true,"lastVote":1}],` +
				`"delinquent":[]}`
		case "getBlockProduction":
			result = `{"context":{"slot":1000},"value":{"byIdentity":{` + byIdentity + `},"range":{"firstSlot":960,"lastSlot":1000}}}`
		default:
			t.Errorf("unexpected method %q", req.Method)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": json.RawMessage(result)})
	}))
	t.Cleanup(server.Close)
	return rpc.New(server.URL, rpc.Options{})
}

// The RPC reports block production for every leader identity the endpoint
// knows about. Duties must report the identity behind the configured vote
// account, and it must report the same row on every run.
func TestDutiesSelectsTheVoteAccountsIdentity(t *testing.T) {
	client := dutiesServer(t, `"`+targetNode+`":[12,9],"`+decoyNode+`":[40,10]`, nil)
	epoch := rpc.EpochInfo{AbsoluteSlot: 1000, Epoch: 7, SlotIndex: 40, SlotsInEpoch: 432000}

	for i := 0; i < 50; i++ {
		row, err := Duties(context.Background(), client, targetVote, &epoch)
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if row.LeaderSlots != 12 || row.Blocks != 9 {
			t.Fatalf("run %d: reported another identity's production: %+v", i, row)
		}
	}
}

// A vote account with no leader slots this epoch is unknown evidence, not
// another validator's numbers.
func TestDutiesReportsUnknownWhenTheIdentityHasNoProduction(t *testing.T) {
	client := dutiesServer(t, `"`+decoyNode+`":[40,10]`, nil)
	epoch := rpc.EpochInfo{AbsoluteSlot: 1000, Epoch: 7, SlotIndex: 40, SlotsInEpoch: 432000}

	row, err := Duties(context.Background(), client, targetVote, &epoch)
	if err == nil {
		t.Fatalf("expected an error, got %+v", row)
	}
	if row.LeaderSlots != 0 || row.Blocks != 0 {
		t.Fatalf("a failed observation became a value: %+v", row)
	}
}
