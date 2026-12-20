package platform

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type emptyResponsePage struct {
	authenticated                          bool
	classroomCalls, userCalls, navigations int
}

func (p *emptyResponsePage) Navigate(context.Context, string) error {
	p.navigations++
	p.authenticated = true
	return nil
}
func (p *emptyResponsePage) Eval(_ context.Context, js string, out any) error {
	r := response{Status: 200, Empty: true}
	switch {
	case strings.Contains(js, "/tt-common/user/current"):
		p.userCalls++
		if p.authenticated {
			r = resp(`{"name":"测试用户"}`)
		}
	case strings.Contains(js, "/tt-classroom/list"):
		p.classroomCalls++
		if p.classroomCalls > 1 {
			r = resp(`{"classroomListInfo":{"rows":[]}}`)
		}
	default:
		return errors.New("unexpected page evaluation")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func TestCheckSessionRecoversFromHTTP200EmptyBody(t *testing.T) {
	p := &emptyResponsePage{}
	c := Client{Page: p, BaseURL: "https://example.invalid/tempo-talents/"}
	if err := c.CheckSession(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p.navigations != 1 || p.userCalls != 2 {
		t.Fatalf("navigations=%d user=%d", p.navigations, p.userCalls)
	}
}

func TestEmptyGatewayResponseConfirmsUserBeforeRelogin(t *testing.T) {
	for _, valid := range []bool{false, true} {
		p := &emptyResponsePage{authenticated: valid}
		c := Client{Page: p, BaseURL: "https://example.invalid/tempo-talents/"}
		_, err := c.ListClassrooms(context.Background())
		if valid {
			if err == nil || p.navigations != 0 || p.classroomCalls != 1 || p.userCalls != 1 {
				t.Fatalf("valid session was replayed: err=%v page=%+v", err, p)
			}
		} else if err != nil || p.navigations != 1 || p.classroomCalls != 2 || p.userCalls != 2 {
			t.Fatalf("expired session not recovered: err=%v page=%+v", err, p)
		}
	}
}

func TestSessionMissingRejectsUnknownGatewayFailures(t *testing.T) {
	for _, r := range []response{{Status: 500}, {Status: 200}, {Status: 200, JSON: &envelope{Success: false, Message: "服务繁忙"}}} {
		if sessionMissing(r) {
			t.Fatalf("unknown failure treated as expiry: %+v", r)
		}
	}
	if !sessionMissing(resp(`null`)) {
		t.Fatal("null current user was not treated as missing")
	}
}
