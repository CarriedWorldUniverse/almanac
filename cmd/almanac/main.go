// Command almanac is the CWB configuration & internal-secrets gRPC service. It
// runs behind interchange-gateway over mTLS; identity comes from cwb-* gRPC
// metadata injected by the gateway.
//
// Config (env):
//
//	ALMANAC_GRPC_ADDR    listen address (default :8083)
//	ALMANAC_DB           sqlite path (default /var/lib/cwb/almanac.db)
//	ALMANAC_ORG_SEED     base64 org base seed (single-org dev/deploy; see seed.go)
//	ALMANAC_TLS_CERT     path to server TLS certificate (PEM)
//	ALMANAC_TLS_KEY      path to server TLS private key (PEM)
//	ALMANAC_TLS_CA       path to client CA certificate (PEM) for mTLS
//	ALMANAC_DEV_INSECURE set to "1" to skip mTLS (local dev only)
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"log"
	"net"
	"os"

	"github.com/CarriedWorldUniverse/almanac"
	cwbv1 "github.com/CarriedWorldUniverse/cwb-proto/gen/go/cwb/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	addr := env("ALMANAC_GRPC_ADDR", ":8083")
	dbPath := env("ALMANAC_DB", "/var/lib/cwb/almanac.db")

	svc, err := almanac.New(context.Background(), almanac.Config{
		DBPath: dbPath,
	})
	if err != nil {
		log.Fatalf("almanac: open %q: %v", dbPath, err)
	}
	defer svc.Close()

	grpcSrv := grpc.NewServer(serverOptions()...)
	cwbv1.RegisterConfigServiceServer(grpcSrv, almanac.NewConfigServer(svc))
	cwbv1.RegisterSecretServiceServer(grpcSrv, almanac.NewSecretServer(svc))
	cwbv1.RegisterAlmanacAdminServiceServer(grpcSrv, almanac.NewAdminServer(svc))

	healthSrv := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcSrv, healthSrv)
	healthSrv.SetServingStatus("cwb.v1.ConfigService", grpc_health_v1.HealthCheckResponse_SERVING)
	healthSrv.SetServingStatus("cwb.v1.SecretService", grpc_health_v1.HealthCheckResponse_SERVING)
	healthSrv.SetServingStatus("cwb.v1.AlmanacAdminService", grpc_health_v1.HealthCheckResponse_SERVING)

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("almanac: listen %s: %v", addr, err)
	}
	log.Printf("almanac gRPC listening on %s (db=%s)", addr, dbPath)
	if err := grpcSrv.Serve(lis); err != nil {
		log.Fatalf("almanac: serve: %v", err)
	}
}

// serverOptions builds the gRPC server options. When the TLS env vars are set
// the server enforces mTLS (RequireAndVerifyClientCert). Insecure mode requires
// an explicit ALMANAC_DEV_INSECURE=1 opt-in; missing certs without the opt-in
// cause a fatal startup error.
func serverOptions() []grpc.ServerOption {
	certFile := os.Getenv("ALMANAC_TLS_CERT")
	keyFile := os.Getenv("ALMANAC_TLS_KEY")
	caFile := os.Getenv("ALMANAC_TLS_CA")
	if certFile == "" || keyFile == "" || caFile == "" {
		if os.Getenv("ALMANAC_DEV_INSECURE") == "1" {
			log.Printf("almanac: ALMANAC_DEV_INSECURE=1 — starting WITHOUT mTLS (dev only)")
			return nil
		}
		log.Fatalf("almanac: mTLS required — set ALMANAC_TLS_CERT/_KEY/_CA (or ALMANAC_DEV_INSECURE=1 for local dev)")
	}

	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		log.Fatalf("almanac: tls: load cert/key: %v", err)
	}
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		log.Fatalf("almanac: tls: read CA: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		log.Fatalf("almanac: tls: no certs parsed from CA file %s", caFile)
	}
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS13,
	}
	return []grpc.ServerOption{grpc.Creds(credentials.NewTLS(tlsCfg))}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
