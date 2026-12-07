package report

import (
	"encoding/xml"
	"fmt"
	"io"
	"strconv"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
)

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Name     string       `xml:"name,attr"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Time     string       `xml:"time,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name       string      `xml:"name,attr"`
	Tests      int         `xml:"tests,attr"`
	Failures   int         `xml:"failures,attr"`
	Time       string      `xml:"time,attr"`
	Timestamp  string      `xml:"timestamp,attr,omitempty"`
	Properties []junitProp `xml:"properties>property,omitempty"`
	Cases      []junitCase `xml:"testcase"`
}

type junitProp struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	ClassName string        `xml:"classname,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Text    string `xml:",chardata"`
}

// JUnit writes the JUnit XML of finished runs: one test suite per run, a test case for the run status (failed for
// any end other than done) and one per pass criterion checked at each level.
func JUnit(w io.Writer, runs []*service.RunDetail) error {
	out := junitSuites{Name: "reqfire"}
	var total float64
	for _, d := range runs {
		s := suiteOf(d)
		out.Suites = append(out.Suites, s)
		out.Tests += s.Tests
		out.Failures += s.Failures
		f, _ := strconv.ParseFloat(s.Time, 64)
		total += f
	}
	out.Time = strconv.FormatFloat(total, 'f', 3, 64)
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(out); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func suiteOf(d *service.RunDetail) junitSuite {
	r := d.Run
	unit := "agents"
	if d.Config.Mode == engine.ModeRate {
		unit = "req/s"
	}
	class := "reqfire." + r.EntryName
	s := junitSuite{Name: fmt.Sprintf("run #%d %s", r.ID, r.EntryName),
		Properties: []junitProp{{"run", strconv.FormatUint(uint64(r.ID), 10)}, {"mode", r.Mode}, {"status", r.Status}, {"verdict", r.Verdict}}}
	if r.PlanName != "" {
		s.Properties = append(s.Properties, junitProp{"plan", r.PlanName})
	}
	if r.StartedAt != nil {
		s.Timestamp = r.StartedAt.UTC().Format("2006-01-02T15:04:05")
		if r.EndedAt != nil {
			s.Time = strconv.FormatFloat(r.EndedAt.Sub(*r.StartedAt).Seconds(), 'f', 3, 64)
		}
	}
	if s.Time == "" {
		s.Time = "0.000"
	}
	status := junitCase{Name: "status", ClassName: class}
	if r.Status != model.StatusDone {
		msg := "run ended " + r.Status
		if r.Reason != "" {
			msg += ": " + r.Reason
		}
		status.Failure = &junitFailure{Message: msg, Type: r.Status, Text: msg}
	}
	s.Cases = append(s.Cases, status)
	for _, c := range d.Checks {
		sc := c.Scenario
		if sc == "" {
			sc = "all"
		}
		// the level ordinal keeps the repeated levels of a spike (20, 100, 20) apart
		tc := junitCase{Name: fmt.Sprintf("L%d %d %s %s %s", c.Level+1, c.Agents, unit, sc, c.Metric), ClassName: class}
		if !c.Passed {
			msg := fmt.Sprintf("measured %s, limit %s", c.Measured, c.Threshold)
			tc.Failure = &junitFailure{Message: msg, Type: c.Metric, Text: msg}
		}
		s.Cases = append(s.Cases, tc)
	}
	s.Tests = len(s.Cases)
	for _, c := range s.Cases {
		if c.Failure != nil {
			s.Failures++
		}
	}
	return s
}
