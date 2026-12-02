package gitimport

import (
	"context"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
)

// UpdateSources lists the update sources of the library's imported skills, in the order their first skill
// appears. It reads the library only; nothing is downloaded.
func (useCase *GitImportUseCase) UpdateSources(ctx context.Context) ([]UpdateSourceDto, error) {
	snapshot, err := useCase.library.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	sources := []UpdateSourceDto{}
	positions := map[string]int{}
	for _, librarySkill := range snapshot.Skills {
		source, imported := hub.NewUpdateSourceVo(librarySkill)
		if !imported {
			continue
		}
		position, found := positions[source.Key]
		if !found {
			position = len(sources)
			positions[source.Key] = position
			sources = append(sources, UpdateSourceDto{Key: source.Key, Name: source.Name, From: source.From})
		}
		sources[position].Skills = append(sources[position].Skills, librarySkill.Name)
	}
	return sources, nil
}

// PreviewUpdate tells what updating the given sources would do to each of their skills, without changing
// anything; skills the developer edited that have a newer version come back as conflicts.
func (useCase *GitImportUseCase) PreviewUpdate(ctx context.Context, sources []string) (RefreshReportDto, error) {
	return useCase.Refresh(ctx, RefreshRequest{Sources: sources, Policy: PolicyAsk, DryRun: true})
}

// CheckSource finds out what updating one source would do, without changing anything.
func (useCase *GitImportUseCase) CheckSource(ctx context.Context, key string) (SourceCheckDto, error) {
	report, err := useCase.PreviewUpdate(ctx, []string{key})
	if err != nil {
		return SourceCheckDto{}, err
	}
	check := SourceCheckDto{Mark: MarkUpToDate, Items: report.Items, Notices: report.Notices}
	unreachable := 0
	for _, item := range report.Items {
		switch item.Status {
		case StatusNotListed:
			check.Mark = MarkNoLongerListed
			return check, nil
		case StatusUnreachable:
			unreachable++
			if check.Reason == "" {
				check.Reason = item.Message
			}
		case StatusUpdated, StatusConflict, StatusAdded:
			check.Mark = MarkUpdateAvailable
		}
	}
	if unreachable > 0 && unreachable == len(report.Items) {
		check.Mark = MarkUnreachable
		return check, nil
	}
	if len(report.Notices) > 0 {
		check.Mark, check.Reason = MarkUpdateAvailable, report.Notices[0]
	}
	return check, nil
}
