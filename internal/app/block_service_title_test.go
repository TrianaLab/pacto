package app

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// R14-33: an interface's document is titled <service>-<interface>, said once: payments-refund-api's api is titled
// payments-refund-api, never payments-refund-api-api
func TestInlineInterfaceTitleNamesTheServiceOnce(t *testing.T) {
	for svc, want := range map[string]string{"payments-refund-api": "title: payments-refund-api,", "orders": "title: orders-api,"} {
		_, files := inlineInterfaces(svc, []block.InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}})
		if got := string(files["interfaces/api.yaml"]); !strings.Contains(got, want) {
			t.Errorf("%s: %q lacks %q", svc, got, want)
		}
	}
}
