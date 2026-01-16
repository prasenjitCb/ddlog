package correlator

import (
	"sort"
	"strings"
)

// Scorer calculates relevance scores for correlation results
type Scorer struct{}

// NewScorer creates a new scorer
func NewScorer() *Scorer {
	return &Scorer{}
}

// ScoreCodeMatch scores a code match based on various factors
func (s *Scorer) ScoreCodeMatch(match *CodeMatch) float64 {
	score := 0.0
	weights := map[string]float64{
		"match_type":     0.4,
		"file_exists":    0.2,
		"function_match": 0.2,
		"line_valid":     0.1,
		"code_quality":   0.1,
	}

	// Match type score
	switch match.MatchType {
	case "exact":
		score += weights["match_type"] * 1.0
	case "fuzzy":
		score += weights["match_type"] * 0.6
	case "filename":
		score += weights["match_type"] * 0.4
	default:
		score += weights["match_type"] * 0.0
	}

	// File exists score
	if match.FilePath != "" {
		score += weights["file_exists"]
	}

	// Function match score (if function name matches code content)
	if match.Function != "" && match.Code != "" {
		if strings.Contains(match.Code, match.Function) {
			score += weights["function_match"]
		} else {
			score += weights["function_match"] * 0.5 // Partial credit
		}
	}

	// Line validity score
	if match.Line > 0 && match.Code != "" {
		score += weights["line_valid"]
	}

	// Code quality score (not empty, not just whitespace)
	if match.Code != "" && strings.TrimSpace(match.Code) != "" {
		score += weights["code_quality"]
	}

	// Normalize to 0-1
	if score > 1.0 {
		score = 1.0
	}

	return score
}

// ScoreCorrelationResult calculates overall confidence for a correlation result
func (s *Scorer) ScoreCorrelationResult(result *CorrelationResult) float64 {
	if len(result.CodeMatches) == 0 && len(result.ErrorMatches) == 0 {
		return 0.0
	}

	totalScore := 0.0
	count := 0

	// Score code matches from stack trace
	for _, match := range result.CodeMatches {
		matchScore := s.ScoreCodeMatch(match)
		match.Confidence = matchScore // Update individual match confidence
		totalScore += matchScore
		count++
	}

	// Score error message matches
	for _, errorMatch := range result.ErrorMatches {
		totalScore += errorMatch.Confidence
		count++
	}

	if count == 0 {
		return 0.0
	}

	avgScore := totalScore / float64(count)

	// Boost score if we have both stack trace and error matches
	if len(result.CodeMatches) > 0 && len(result.ErrorMatches) > 0 {
		avgScore *= 1.1
		if avgScore > 1.0 {
			avgScore = 1.0
		}
	}

	return avgScore
}

// RankResults sorts correlation results by confidence (highest first)
func (s *Scorer) RankResults(results []*CorrelationResult) []*CorrelationResult {
	sort.Slice(results, func(i, j int) bool {
		return results[i].Confidence > results[j].Confidence
	})
	return results
}

// RankCodeMatches sorts code matches by confidence (highest first)
func (s *Scorer) RankCodeMatches(matches []*CodeMatch) []*CodeMatch {
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].Confidence > matches[j].Confidence
	})
	return matches
}
