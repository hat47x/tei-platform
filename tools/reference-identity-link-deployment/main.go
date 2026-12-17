// Command reference-identity-link-deployment assembles the B2B identity link
// path over real PostgreSQL: the operator's provision decision (POST) and the
// three-stage person-resolved read path (GET) in one Host.
//
// この配備参照は、provisionがHost経路の内側で動くことを実測する。provisionは
// 演operatorの決定（actor・basis付き）であり、resolveは既存の三段合成
// （decidedbinding.ResolveLink → decidedbinding.ResolvePerson → orgperson）である。両方とも
// identity_linkの表とperson_linkの表を読むが、provisionだけが書く。Authority（security.authorize）を作らない。
package main

import (
	"flag"
	"fmt"
	"os"
)

// dsnEnv names the environment variable that carries the PostgreSQL connection
// string. The connection secret stays out of the config file, out of argv, and
// out of logs (plan/NOW.md).
const dsnEnv = "TEI_IDENTITY_LINK_DEPLOYMENT_PG_DSN"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr *os.File) error {
	flags := flag.NewFlagSet("reference-identity-link-deployment", flag.ContinueOnError)
	var (
		configPath = flags.String("config", "", "deployment config JSON (fixed schema and store names)")
		listen     = flags.String("listen", "", "listen address for the two routes")
	)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *configPath == "" || *listen == "" {
		return fmt.Errorf("this deployment needs -config and -listen")
	}
	c, err := readConfig(*configPath)
	if err != nil {
		return err
	}
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		return fmt.Errorf("%s must carry the PostgreSQL connection string", dsnEnv)
	}

	pool, links, personLinks, directory, err := assemble(dsn, c)
	if err != nil {
		return err
	}
	defer pool.Close()

	// The protected routes are assembled in the serve step; see serve.go.
	return serve(pool, links, personLinks, directory, c, *listen, stdout, stderr)
}
