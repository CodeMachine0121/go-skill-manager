package relay

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// unsafeName matches characters that may not appear in a queue file name.
var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// RelayUseCase runs automatic actions for assistants that need their calls translated.
type RelayUseCase struct {
	commands iCommandProxy
	// queue holds, per conversation, problems reported after a tool that wait for the assistant's next reply.
	queue string
}

// NewRelayUseCase builds the relay; queue is the folder for problems waiting to be delivered.
func NewRelayUseCase(commands iCommandProxy, queue string) *RelayUseCase {
	return &RelayUseCase{commands: commands, queue: queue}
}

// Relay answers one call an assistant makes.
func (useCase *RelayUseCase) Relay(ctx context.Context, request RelayRequest) (RelayResultDto, error) {
	switch request.Assistant {
	case provider.Antigravity:
		return useCase.antigravity(ctx, request)
	case provider.Codex:
		return useCase.codex(ctx, request)
	default:
		return RelayResultDto{}, fmt.Errorf("%s: %w", request.Assistant, ErrUnsupportedAssistant)
	}
}

func (useCase *RelayUseCase) antigravity(ctx context.Context, request RelayRequest) (RelayResultDto, error) {
	call, err := NewAntigravityCallDomain(request.Input)
	if err != nil {
		return RelayResultDto{}, err
	}
	queueFile := filepath.Join(useCase.queue, unsafeName.ReplaceAllString(call.ConversationID(), "_")+".txt")
	if request.Deliver {
		// Delivery is best effort: a queue that cannot be read has nothing to deliver.
		waiting, _ := os.ReadFile(queueFile)
		if len(bytes.TrimSpace(waiting)) == 0 {
			return RelayResultDto{Output: []byte("{}")}, nil
		}
		if err := os.Remove(queueFile); err != nil {
			return RelayResultDto{}, fmt.Errorf("remove %s: %w", queueFile, err)
		}
		return RelayResultDto{Output: systemMessage("Automatic actions reported after your last tool use:\n" + string(bytes.TrimSpace(waiting)))}, nil
	}
	toolMoment := request.Moment == provider.MomentPreToolUse || request.Moment == provider.MomentPostToolUse
	if toolMoment && !NewToolFilterDomain(request.Tools).Matches(call.AuthorTool()) {
		answer, _ := call.Answer(request.Moment, CommandOutcomeVo{})
		return RelayResultDto{Output: answer}, nil
	}
	author := call.AuthorCall(request.Moment)
	outcome, err := useCase.run(ctx, request, author)
	if err != nil {
		return RelayResultDto{}, err
	}
	answer, queued := call.Answer(request.Moment, outcome)
	if queued != "" {
		if err := os.MkdirAll(useCase.queue, 0o700); err != nil {
			return RelayResultDto{}, fmt.Errorf("create %s: %w", useCase.queue, err)
		}
		waiting, _ := os.ReadFile(queueFile)
		if err := os.WriteFile(queueFile, append(waiting, []byte(queued+"\n")...), 0o600); err != nil {
			return RelayResultDto{}, fmt.Errorf("write %s: %w", queueFile, err)
		}
	}
	return RelayResultDto{Output: answer}, nil
}

func (useCase *RelayUseCase) codex(ctx context.Context, request RelayRequest) (RelayResultDto, error) {
	call, err := NewCodexCallDomain(request.Input)
	if err != nil {
		return RelayResultDto{}, err
	}
	result := RelayResultDto{}
	for _, author := range call.AuthorCalls(NewToolFilterDomain(request.Tools)) {
		outcome, err := useCase.run(ctx, request, author)
		if err != nil {
			return RelayResultDto{}, err
		}
		result.Output = append(result.Output, outcome.Output...)
		result.Errors = append(result.Errors, outcome.Errors...)
		if outcome.ExitCode == 2 || result.ExitCode == 0 {
			result.ExitCode = outcome.ExitCode
		}
	}
	return result, nil
}

func (useCase *RelayUseCase) run(ctx context.Context, request RelayRequest, author AuthorCallVo) (CommandOutcomeVo, error) {
	directory := author.Directory
	if info, err := os.Stat(directory); directory == "" || err != nil || !info.IsDir() {
		directory = request.PluginRoot
	}
	outcome, err := useCase.commands.Run(ctx, CommandVo{Command: request.Command, Directory: directory, Input: author.Payload,
		Environment: []string{provider.PluginRootVariable + "=" + request.PluginRoot}})
	if err != nil {
		return CommandOutcomeVo{}, fmt.Errorf("run automatic action: %w", err)
	}
	return outcome, nil
}
