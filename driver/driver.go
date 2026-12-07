package driver

import (
	"context"
	"database/sql/driver"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/option"
)

type bigQueryDriver struct {
}

type bigQueryConfig struct {
	projectID      string
	location       string
	dataSet        string
	scopes         []string
	endpoint       string
	disableAuth    bool
	credentialFile string
	credentialJSON []byte
}

func (b bigQueryDriver) Open(uri string) (driver.Conn, error) {
	if uri == "scanner" {
		return &scannerConnection{}, nil
	}

	config, err := configFromUri(uri)
	if err != nil {
		return nil, err
	}

	return openConnection(config, nil)
}

// Connector is a database/sql connector for one BigQuery connection string whose clients are built
// with extra client options. sql.OpenDB(connector) gives a pool to set as Config.Conn.
type Connector struct {
	config *bigQueryConfig
	extra  []option.ClientOption
}

// NewConnector returns a connector for a BigQuery connection string (the grammar Open takes) whose
// clients get extraOptions after the options the string sets. It lets a caller authenticate in ways
// a connection string can't express, such as an impersonated token source
// (option.WithTokenSource). An option given here doesn't reliably override one the string sets:
// which of two credentials the client library uses depends on its version (some prefer
// credential_file and credential_json to a token source), so when extraOptions carries credentials,
// pass a string that sets none of credential_file, credential_json and disable_auth.
func NewConnector(uri string, extraOptions ...option.ClientOption) (*Connector, error) {
	config, err := configFromUri(uri)
	if err != nil {
		return nil, err
	}
	return &Connector{config: config, extra: append([]option.ClientOption(nil), extraOptions...)}, nil
}

// Connect opens one connection, with its own client, as Open does.
func (c *Connector) Connect(context.Context) (driver.Conn, error) {
	return openConnection(c.config, c.extra)
}

// Driver returns the driver Open belongs to.
func (c *Connector) Driver() driver.Driver {
	return bigQueryDriver{}
}

func openConnection(config *bigQueryConfig, extra []option.ClientOption) (driver.Conn, error) {
	ctx := context.Background()

	opts := []option.ClientOption{option.WithScopes(config.scopes...)}
	if config.endpoint != "" {
		opts = append(opts, option.WithEndpoint(config.endpoint))
	}
	if config.disableAuth {
		opts = append(opts, option.WithoutAuthentication())
	}
	if config.credentialFile != "" {
		//lint:ignore SA1019 the deprecation is about credentials from an untrusted source; this one is named by the connection string, which the application supplies.
		opts = append(opts, option.WithCredentialsFile(config.credentialFile))
	}
	if len(config.credentialJSON) != 0 {
		//lint:ignore SA1019 the deprecation is about credentials from an untrusted source; this one is named by the connection string, which the application supplies.
		opts = append(opts, option.WithCredentialsJSON([]byte(config.credentialJSON)))
	}
	opts = append(opts, extra...)

	client, err := bigquery.NewClient(ctx, config.projectID, opts...)
	if err != nil {
		return nil, err
	}

	return &BigQueryConnection{
		ctx:    ctx,
		client: client,
		config: *config,
	}, nil
}

func configFromUri(uri string) (*bigQueryConfig, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return nil, invalidConnectionStringError(uri)
	}

	if u.Scheme != "bigquery" {
		return nil, fmt.Errorf("invalid prefix, expected bigquery:// got: %s", uri)
	}

	if u.Path == "" {
		return nil, invalidConnectionStringError(uri)
	}

	fields := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(fields) > 2 {
		return nil, invalidConnectionStringError(uri)
	}

	config := &bigQueryConfig{
		projectID:      u.Hostname(),
		dataSet:        fields[len(fields)-1],
		scopes:         getScopes(u.Query()),
		endpoint:       u.Query().Get("endpoint"),
		disableAuth:    u.Query().Get("disable_auth") == "true",
		credentialFile: u.Query().Get("credential_file"),
	}

	if u.Query().Get("credential_json") != "" {
		credentialsJSON, err := base64.StdEncoding.DecodeString(u.Query().Get("credential_json"))
		if err != nil {
			return nil, err
		} else {
			config.credentialJSON = credentialsJSON
		}
	}

	if len(fields) == 2 {
		config.location = fields[0]
	}

	return config, nil
}

func getScopes(query url.Values) []string {
	q := strings.Trim(query.Get("scopes"), ",")
	if q == "" {
		return []string{}
	}
	return strings.Split(q, ",")
}

func invalidConnectionStringError(uri string) error {
	return fmt.Errorf("invalid connection string: %s", uri)
}
