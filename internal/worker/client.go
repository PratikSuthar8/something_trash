package worker

import (
	"context"
	"encoding/json"
	"log"
	

	pb "github.com/innowebix/innowebix/api/go/hook"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	conn *grpc.ClientConn
	cli  pb.HookServiceClient
}

func NewClient(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	cli := pb.NewHookServiceClient(conn)
	return &Client{conn: conn, cli: cli}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

// CallBeforeSaveHook calls the Python worker for a before_save hook.
// Returns validation errors or nil.
func (c *Client) CallBeforeSaveHook(ctx context.Context, hookName, entity string, record map[string]interface{}, contextData map[string]interface{}) ([]string, error) {
	recordJSON, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	ctxJSON, err := json.Marshal(contextData)
	if err != nil {
		return nil, err
	}

	resp, err := c.cli.ExecuteBeforeSave(ctx, &pb.BeforeSaveRequest{
		HookName:    hookName,
		Entity:      entity,
		RecordJson:  recordJSON,
		ContextJson: ctxJSON,
	})
	if err != nil {
		log.Printf("hook worker call failed: %v", err)
		return []string{"Internal hook error"}, nil
	}

	if !resp.Ok {
		return resp.Errors, nil
	}
	return nil, nil
}
