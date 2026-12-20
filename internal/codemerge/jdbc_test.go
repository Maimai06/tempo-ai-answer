package codemerge

import (
	"strings"
	"testing"
)

func TestJDBCRepairRequiresSameVerifiedTarget(t *testing.T) {
	method := `private static Connection getConnection() {
        Connection conn=null;
        Class.forName("test.jdbc.Driver");
        String url="jdbc:mysql://db.invalid:3306/lab?useSSL=false";
        conn=DriverManager.getConnection(url,"lab-user","old-placeholder");
        return conn;
    }`
	target := "class A {" + method + " void business() {} }"
	reference := strings.Replace(method, "old-placeholder", "verified-placeholder", 1)
	got, ok := RepairJDBCConnection(target, reference)
	if !ok || !strings.Contains(got, "verified-placeholder") || !strings.Contains(got, "void business()") || strings.Contains(target, "verified-placeholder") {
		t.Fatal("matching repair failed")
	}
	for _, reference := range []string{method, strings.Replace(reference, "/lab?", "/other?", 1), strings.Replace(reference, "lab-user", "different-user", 1), strings.Replace(reference, "test.jdbc.Driver", "other.Driver", 1), strings.Replace(reference, "db.invalid", "other.invalid", 1), "not JDBC"} {
		if _, ok := RepairJDBCConnection(target, reference); ok {
			t.Fatal("mismatched target accepted")
		}
	}
	secrets := JDBCSecrets(method)
	if len(secrets) != 3 {
		t.Fatal(secrets)
	}
}
