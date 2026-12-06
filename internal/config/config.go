package config

import "os"

type Config struct {
	HTTPAddr               string
	MSSQLServer            string
	MSSQLPort              string
	MSSQLDatabase          string
	MSSQLUID               string
	MSSQLPWD               string
	MSSQLDriver            string
	MSSQLTrustedConnection string
	MSSQLEncrypt           string
	MSSQLTrustServerCert   string
	SessionSecret          string
	AIAPIKey               string
	AIAPIURL               string
	AIModel                string
	AIProvider             string
	AIQuotaCooldown        string
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func FromEnv() Config {
	return Config{
		HTTPAddr:               env("HTTP_ADDR", ":8080"),
		MSSQLServer:            env("MSSQL_SERVER", "localhost"),
		MSSQLPort:              env("MSSQL_PORT", "50609"),
		MSSQLDatabase:          env("MSSQL_DATABASE", "repair"),
		MSSQLUID:               env("MSSQL_UID", ""),
		MSSQLPWD:               os.Getenv("MSSQL_PWD"),
		MSSQLDriver:            env("MSSQL_DRIVER", "ODBC Driver 18 for SQL Server"),
		MSSQLTrustedConnection: env("MSSQL_TRUSTED_CONNECTION", "true"),
		MSSQLEncrypt:           env("MSSQL_ENCRYPT", "false"),
		MSSQLTrustServerCert:   env("MSSQL_TRUST_SERVER_CERTIFICATE", "true"),
		SessionSecret:          os.Getenv("SESSION_SECRET"),
		AIAPIKey:               os.Getenv("AI_API_KEY"),
		AIAPIURL:               env("AI_API_URL", ""),
		AIModel:                env("AI_MODEL", "gemini-2.5-flash"),
		AIProvider:             env("AI_PROVIDER", "gemini"),
		AIQuotaCooldown:        env("AI_QUOTA_COOLDOWN", "10m"),
	}
}
