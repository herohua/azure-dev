// Copyright (c) Microsoft Corporation. All rights reserved.
// Licensed under the MIT License.

package grpcserver

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/azure/azure-dev/cli/azd/pkg/azdext"
	"github.com/azure/azure-dev/cli/azd/pkg/environment"
	"github.com/azure/azure-dev/cli/azd/pkg/workflow"
	"github.com/azure/azure-dev/cli/azd/test/mocks"
)

func Test_WorkflowService_Run_Success(t *testing.T) {
	mockContext := mocks.NewMockContext(t.Context())
	contextType := mock.AnythingOfType("*context.cancelCtx")

	t.Run("Success", func(t *testing.T) {
		testRunner := &TestWorkflowRunner{}
		runner := workflow.NewRunner(testRunner, mockContext.Console)
		testRunner.On("ExecuteContext", contextType, mock.Anything).Return(nil)

		service := NewWorkflowService(runner)

		// Create a valid, non-empty workflow.
		req := &azdext.RunWorkflowRequest{
			Workflow: &azdext.Workflow{
				Name: "testWorkflow",
				Steps: []*azdext.WorkflowStep{
					{
						Command: &azdext.WorkflowCommand{
							Args: []string{"provision"},
						},
					},
				},
			},
		}

		// Act
		resp, err := service.Run(*mockContext.Context, req)

		// Assert
		require.NoError(t, err)
		require.NotNil(t, resp)

		// Verify that the runner's ExecuteContext was invoked with the correct args.
		testRunner.AssertCalled(t, "ExecuteContext", contextType, []string{"provision"})
	})

	t.Run("Failure", func(t *testing.T) {
		expectedErr := errors.New("execution failed")
		testRunner := &TestWorkflowRunner{}
		runner := workflow.NewRunner(testRunner, mockContext.Console)
		testRunner.On("ExecuteContext", contextType, mock.Anything).Return(expectedErr)

		service := NewWorkflowService(runner)

		// Create a valid, non-empty workflow.
		req := &azdext.RunWorkflowRequest{
			Workflow: &azdext.Workflow{
				Name: "testWorkflow",
				Steps: []*azdext.WorkflowStep{
					{
						Command: &azdext.WorkflowCommand{
							Args: []string{"provision"},
						},
					},
				},
			},
		}

		// Act
		resp, err := service.Run(*mockContext.Context, req)

		// Assert
		require.Error(t, err)
		require.Equal(t, codes.Internal, status.Code(err))
		require.Nil(t, resp)

		// Verify that the runner's ExecuteContext was invoked with the correct args.
		testRunner.AssertCalled(t, "ExecuteContext", contextType, []string{"provision"})
	})

	t.Run("EnvironmentAlreadyExists", func(t *testing.T) {
		envExistsErr := fmt.Errorf("creating environment 'myenv': %w", environment.ErrExists)
		testRunner := &TestWorkflowRunner{}
		runner := workflow.NewRunner(testRunner, mockContext.Console)
		testRunner.On("ExecuteContext", contextType, mock.Anything).Return(envExistsErr)

		service := NewWorkflowService(runner)

		req := &azdext.RunWorkflowRequest{
			Workflow: &azdext.Workflow{
				Name: "env new",
				Steps: []*azdext.WorkflowStep{
					{Command: &azdext.WorkflowCommand{Args: []string{"env", "new", "myenv"}}},
				},
			},
		}

		resp, err := service.Run(*mockContext.Context, req)

		require.Error(t, err)
		require.Equal(t, codes.AlreadyExists, status.Code(err))
		require.Nil(t, resp)
	})
}

func TestWorkflowService_Run_PreservesTraceContext(t *testing.T) {
	t.Parallel()

	traceID, err := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	require.NoError(t, err)
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)
	ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	}))

	commandRunner := &traceCapturingWorkflowRunner{}
	runner := workflow.NewRunner(commandRunner, mocks.NewMockContext(t.Context()).Console)
	service := NewWorkflowService(runner)
	_, err = service.Run(ctx, &azdext.RunWorkflowRequest{
		Workflow: &azdext.Workflow{
			Name: "launch-agent-inspector",
			Steps: []*azdext.WorkflowStep{
				{Command: &azdext.WorkflowCommand{Args: []string{
					"ai", "inspector", "launch", "--silent",
				}}},
			},
		},
	})
	require.NoError(t, err)
	require.Equal(t, traceID, commandRunner.spanContext.TraceID())
	require.Equal(t, spanID, commandRunner.spanContext.SpanID())
}

// Updated TestWorkflowRunner using testify/mock.
type TestWorkflowRunner struct {
	mock.Mock
}

type traceCapturingWorkflowRunner struct {
	spanContext trace.SpanContext
}

func (r *traceCapturingWorkflowRunner) ExecuteContext(ctx context.Context, _ []string) error {
	r.spanContext = trace.SpanContextFromContext(ctx)
	return nil
}

// ExecuteContext implements workflow.AzdCommandRunner using testify/mock.
func (r *TestWorkflowRunner) ExecuteContext(ctx context.Context, args []string) error {
	ret := r.Called(ctx, args)
	return ret.Error(0)
}

func TestWorkflowService_Run_NilWorkflow(t *testing.T) {
	t.Parallel()
	svc := NewWorkflowService(nil)
	_, err := svc.Run(t.Context(), &azdext.RunWorkflowRequest{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "workflow is empty")
}

func TestWorkflowService_Run_EmptySteps(t *testing.T) {
	t.Parallel()
	svc := NewWorkflowService(nil)
	_, err := svc.Run(t.Context(), &azdext.RunWorkflowRequest{
		Workflow: &azdext.Workflow{Name: "test", Steps: []*azdext.WorkflowStep{}},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "workflow is empty")
}

func TestWorkflowService_Run_StepNilCommand(t *testing.T) {
	t.Parallel()
	svc := NewWorkflowService(nil)
	_, err := svc.Run(t.Context(), &azdext.RunWorkflowRequest{
		Workflow: &azdext.Workflow{
			Name: "test",
			Steps: []*azdext.WorkflowStep{
				{Command: nil},
			},
		},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "step command is empty")
}

func TestWorkflowService_Run_StepEmptyArgs(t *testing.T) {
	t.Parallel()
	svc := NewWorkflowService(nil)
	_, err := svc.Run(t.Context(), &azdext.RunWorkflowRequest{
		Workflow: &azdext.Workflow{
			Name: "test",
			Steps: []*azdext.WorkflowStep{
				{Command: &azdext.WorkflowCommand{Args: []string{}}},
			},
		},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "step command is empty")
}
