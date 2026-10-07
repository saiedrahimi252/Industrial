package config

import "os"

type Config struct {
	HTTPAddr                 string
	MSSQLServer              string
	MSSQLPort                string
	MSSQLDatabase            string
	MSSQLUID                 string
	MSSQLPWD                 string
	MSSQLDriver              string
	MSSQLTrustedConnection   string
	MSSQLEncrypt             string
	MSSQLTrustServerCert     string
	SessionSecret            string
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func FromEnv() Config {
	return Config{
		HTTPAddr:               env("HTTP_ADDR", ":8081"),
		MSSQLServer:            env("MSSQL_SERVER", "localhost\\SQLEXPRESS"),
		MSSQLPort:              env("MSSQL_PORT", ""),
		MSSQLDatabase:          env("MSSQL_DATABASE", "repair"),
		MSSQLUID:               env("MSSQL_UID", ""),
		MSSQLPWD:               os.Getenv("MSSQL_PWD"),
		MSSQLDriver:            env("MSSQL_DRIVER", "ODBC Driver 18 for SQL Server"),
		MSSQLTrustedConnection: env("MSSQL_TRUSTED_CONNECTION", "true"),
		MSSQLEncrypt:           env("MSSQL_ENCRYPT", "false"),
		MSSQLTrustServerCert:   env("MSSQL_TRUST_SERVER_CERTIFICATE", "true"),
		SessionSecret:          os.Getenv("SESSION_SECRET"),
	}
}
