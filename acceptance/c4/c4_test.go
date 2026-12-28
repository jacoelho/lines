package c4_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/c4"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

// The examples of the documentation page.
const (
	context1 = `    C4Context
      title System Context diagram for Internet Banking System
      Enterprise_Boundary(b0, "BankBoundary0") {
        Person(customerA, "Banking Customer A", "A customer of the bank, with personal bank accounts.")
        Person(customerB, "Banking Customer B")
        Person_Ext(customerC, "Banking Customer C", "desc")

        Person(customerD, "Banking Customer D", "A customer of the bank, <br/> with personal bank accounts.")

        System(SystemAA, "Internet Banking System", "Allows customers to view information about their bank accounts, and make payments.")

        Enterprise_Boundary(b1, "BankBoundary") {

          SystemDb_Ext(SystemE, "Mainframe Banking System", "Stores all of the core banking information about customers, accounts, transactions, etc.")

          System_Boundary(b2, "BankBoundary2") {
            System(SystemA, "Banking System A")
            System(SystemB, "Banking System B", "A system of the bank, with personal bank accounts. next line.")
          }

          System_Ext(SystemC, "E-mail system", "The internal Microsoft Exchange e-mail system.")
          SystemDb(SystemD, "Banking System D Database", "A system of the bank, with personal bank accounts.")

          Boundary(b3, "BankBoundary3", "boundary") {
            SystemQueue(SystemF, "Banking System F Queue", "A system of the bank.")
            SystemQueue_Ext(SystemG, "Banking System G Queue", "A system of the bank, with personal bank accounts.")
          }
        }
      }

      BiRel(customerA, SystemAA, "Uses")
      BiRel(SystemAA, SystemE, "Uses")
      Rel(SystemAA, SystemC, "Sends e-mails", "SMTP")
      Rel(SystemC, customerA, "Sends e-mails to")

      UpdateElementStyle(customerA, $fontColor="red", $bgColor="grey", $borderColor="red")
      UpdateRelStyle(customerA, SystemAA, $textColor="blue", $lineColor="blue", $offsetX="5")
      UpdateRelStyle(SystemAA, SystemE, $textColor="blue", $lineColor="blue", $offsetY="-10")
      UpdateRelStyle(SystemAA, SystemC, $textColor="blue", $lineColor="blue", $offsetY="-40", $offsetX="-50")
      UpdateRelStyle(SystemC, customerA, $textColor="red", $lineColor="red", $offsetX="-50", $offsetY="20")

      UpdateLayoutConfig($c4ShapeInRow="3", $c4BoundaryInRow="1")


`
	contextAgain = `    C4Context
      title System Context diagram for Internet Banking System
      Enterprise_Boundary(b0, "BankBoundary0") {
        Person(customerA, "Banking Customer A", "A customer of the bank, with personal bank accounts.")
        Person(customerB, "Banking Customer B")
        Person_Ext(customerC, "Banking Customer C", "desc")

        Person(customerD, "Banking Customer D", "A customer of the bank, <br/> with personal bank accounts.")

        System(SystemAA, "Internet Banking System", "Allows customers to view information about their bank accounts, and make payments.")

        Enterprise_Boundary(b1, "BankBoundary") {

          SystemDb_Ext(SystemE, "Mainframe Banking System", "Stores all of the core banking information about customers, accounts, transactions, etc.")

          System_Boundary(b2, "BankBoundary2") {
            System(SystemA, "Banking System A")
            System(SystemB, "Banking System B", "A system of the bank, with personal bank accounts. next line.")
          }

          System_Ext(SystemC, "E-mail system", "The internal Microsoft Exchange e-mail system.")
          SystemDb(SystemD, "Banking System D Database", "A system of the bank, with personal bank accounts.")

          Boundary(b3, "BankBoundary3", "boundary") {
            SystemQueue(SystemF, "Banking System F Queue", "A system of the bank.")
            SystemQueue_Ext(SystemG, "Banking System G Queue", "A system of the bank, with personal bank accounts.")
          }
        }
      }

      BiRel(customerA, SystemAA, "Uses")
      BiRel(SystemAA, SystemE, "Uses")
      Rel(SystemAA, SystemC, "Sends e-mails", "SMTP")
      Rel(SystemC, customerA, "Sends e-mails to")

      UpdateElementStyle(customerA, $fontColor="red", $bgColor="grey", $borderColor="red")
      UpdateRelStyle(customerA, SystemAA, $textColor="blue", $lineColor="blue", $offsetX="5")
      UpdateRelStyle(SystemAA, SystemE, $textColor="blue", $lineColor="blue", $offsetY="-10")
      UpdateRelStyle(SystemAA, SystemC, $textColor="blue", $lineColor="blue", $offsetY="-40", $offsetX="-50")
      UpdateRelStyle(SystemC, customerA, $textColor="red", $lineColor="red", $offsetX="-50", $offsetY="20")

      UpdateLayoutConfig($c4ShapeInRow="3", $c4BoundaryInRow="1")

`
	containers = `    C4Container
    title Container diagram for Internet Banking System

    System_Ext(email_system, "E-Mail System", "The internal Microsoft Exchange system", $tags="v1.0")
    Person(customer, Customer, "A customer of the bank, with personal bank accounts", $tags="v1.0")

    Container_Boundary(c1, "Internet Banking") {
        Container(spa, "Single-Page App", "JavaScript, Angular", "Provides all the Internet banking functionality to customers via their web browser")
        Container_Ext(mobile_app, "Mobile App", "C#, Xamarin", "Provides a limited subset of the Internet banking functionality to customers via their mobile device")
        Container(web_app, "Web Application", "Java, Spring MVC", "Delivers the static content and the Internet banking SPA")
        ContainerDb(database, "Database", "SQL Database", "Stores user registration information, hashed auth credentials, access logs, etc.")
        ContainerDb_Ext(backend_api, "API Application", "Java, Docker Container", "Provides Internet banking functionality via API")

    }

    System_Ext(banking_system, "Mainframe Banking System", "Stores all of the core banking information about customers, accounts, transactions, etc.")

    Rel(customer, web_app, "Uses", "HTTPS")
    UpdateRelStyle(customer, web_app, $offsetY="60", $offsetX="90")
    Rel(customer, spa, "Uses", "HTTPS")
    UpdateRelStyle(customer, spa, $offsetY="-40")
    Rel(customer, mobile_app, "Uses")
    UpdateRelStyle(customer, mobile_app, $offsetY="-30")

    Rel(web_app, spa, "Delivers")
    UpdateRelStyle(web_app, spa, $offsetX="130")
    Rel(spa, backend_api, "Uses", "async, JSON/HTTPS")
    Rel(mobile_app, backend_api, "Uses", "async, JSON/HTTPS")
    Rel_Back(database, backend_api, "Reads from and writes to", "sync, JDBC")

    Rel(email_system, customer, "Sends e-mails to")
    UpdateRelStyle(email_system, customer, $offsetX="-45")
    Rel(backend_api, email_system, "Sends e-mails using", "sync, SMTP")
    UpdateRelStyle(backend_api, email_system, $offsetY="-60")
    Rel(backend_api, banking_system, "Uses", "sync/async, XML/HTTPS")
    UpdateRelStyle(backend_api, banking_system, $offsetY="-50", $offsetX="-140")

`
	components = `    C4Component
    title Component diagram for Internet Banking System - API Application

    Container(spa, "Single Page Application", "javascript and angular", "Provides all the internet banking functionality to customers via their web browser.")
    Container(ma, "Mobile App", "Xamarin", "Provides a limited subset to the internet banking functionality to customers via their mobile device.")
    ContainerDb(db, "Database", "Relational Database Schema", "Stores user registration information, hashed authentication credentials, access logs, etc.")
    System_Ext(mbs, "Mainframe Banking System", "Stores all of the core banking information about customers, accounts, transactions, etc.")

    Container_Boundary(api, "API Application") {
        Component(sign, "Sign In Controller", "MVC Rest Controller", "Allows users to sign in to the internet banking system")
        Component(accounts, "Accounts Summary Controller", "MVC Rest Controller", "Provides customers with a summary of their bank accounts")
        Component(security, "Security Component", "Spring Bean", "Provides functionality related to singing in, changing passwords, etc.")
        Component(mbsfacade, "Mainframe Banking System Facade", "Spring Bean", "A facade onto the mainframe banking system.")

        Rel(sign, security, "Uses")
        Rel(accounts, mbsfacade, "Uses")
        Rel(security, db, "Read & write to", "JDBC")
        Rel(mbsfacade, mbs, "Uses", "XML/HTTPS")
    }

    Rel_Back(spa, sign, "Uses", "JSON/HTTPS")
    Rel(spa, accounts, "Uses", "JSON/HTTPS")

    Rel(ma, sign, "Uses", "JSON/HTTPS")
    Rel(ma, accounts, "Uses", "JSON/HTTPS")

    UpdateRelStyle(spa, sign, $offsetY="-40")
    UpdateRelStyle(spa, accounts, $offsetX="40", $offsetY="40")

    UpdateRelStyle(ma, sign, $offsetX="-90", $offsetY="40")
    UpdateRelStyle(ma, accounts, $offsetY="-40")

        UpdateRelStyle(sign, security, $offsetX="-160", $offsetY="10")
        UpdateRelStyle(accounts, mbsfacade, $offsetX="140", $offsetY="10")
        UpdateRelStyle(security, db, $offsetY="-40")
        UpdateRelStyle(mbsfacade, mbs, $offsetY="-40")

`
	steps = `    C4Dynamic
    title Dynamic diagram for Internet Banking System - API Application

    ContainerDb(c4, "Database", "Relational Database Schema", "Stores user registration information, hashed authentication credentials, access logs, etc.")
    Container(c1, "Single-Page Application", "JavaScript and Angular", "Provides all of the Internet banking functionality to customers via their web browser.")
    Container_Boundary(b, "API Application") {
      Component(c3, "Security Component", "Spring Bean", "Provides functionality Related to signing in, changing passwords, etc.")
      Component(c2, "Sign In Controller", "Spring MVC Rest Controller", "Allows users to sign in to the Internet Banking System.")
    }
    Rel(c1, c2, "Submits credentials to", "JSON/HTTPS")
    Rel(c2, c3, "Calls isAuthenticated() on")
    Rel(c3, c4, "select * from users where username = ?", "JDBC")

    UpdateRelStyle(c1, c2, $textColor="red", $offsetY="-40")
    UpdateRelStyle(c2, c3, $textColor="red", $offsetX="-40", $offsetY="60")
    UpdateRelStyle(c3, c4, $textColor="red", $offsetY="-40", $offsetX="10")

`
	deployment = `    C4Deployment
    title Deployment Diagram for Internet Banking System - Live

    Deployment_Node(mob, "Customer's mobile device", "Apple IOS or Android"){
        Container(mobile, "Mobile App", "Xamarin", "Provides a limited subset of the Internet Banking functionality to customers via their mobile device.")
    }

    Deployment_Node(comp, "Customer's computer", "Microsoft Windows or Apple macOS"){
        Deployment_Node(browser, "Web Browser", "Google Chrome, Mozilla Firefox,<br/> Apple Safari or Microsoft Edge"){
            Container(spa, "Single Page Application", "JavaScript and Angular", "Provides all of the Internet Banking functionality to customers via their web browser.")
        }
    }

    Deployment_Node(plc, "Big Bank plc", "Big Bank plc data center"){
        Deployment_Node(dn, "bigbank-api*** x8", "Ubuntu 16.04 LTS"){
            Deployment_Node(apache, "Apache Tomcat", "Apache Tomcat 8.x"){
                Container(api, "API Application", "Java and Spring MVC", "Provides Internet Banking functionality via a JSON/HTTPS API.")
            }
        }
        Deployment_Node(bb2, "bigbank-web*** x4", "Ubuntu 16.04 LTS"){
            Deployment_Node(apache2, "Apache Tomcat", "Apache Tomcat 8.x"){
                Container(web, "Web Application", "Java and Spring MVC", "Delivers the static content and the Internet Banking single page application.")
            }
        }
        Deployment_Node(bigbankdb01, "bigbank-db01", "Ubuntu 16.04 LTS"){
            Deployment_Node(oracle, "Oracle - Primary", "Oracle 12c"){
                ContainerDb(db, "Database", "Relational Database Schema", "Stores user registration information, hashed authentication credentials, access logs, etc.")
            }
        }
        Deployment_Node(bigbankdb02, "bigbank-db02", "Ubuntu 16.04 LTS") {
            Deployment_Node(oracle2, "Oracle - Secondary", "Oracle 12c") {
                ContainerDb(db2, "Database", "Relational Database Schema", "Stores user registration information, hashed authentication credentials, access logs, etc.")
            }
        }
    }

    Rel(mobile, api, "Makes API calls to", "json/HTTPS")
    Rel(spa, api, "Makes API calls to", "json/HTTPS")
    Rel_U(web, spa, "Delivers to the customer's web browser")
    Rel(api, db, "Reads from and writes to", "JDBC")
    Rel(api, db2, "Reads from and writes to", "JDBC")
    Rel_R(db, db2, "Replicates data to")

    UpdateRelStyle(spa, api, $offsetY="-40")
    UpdateRelStyle(web, spa, $offsetY="-40")
    UpdateRelStyle(api, db, $offsetY="-20", $offsetX="5")
    UpdateRelStyle(api, db2, $offsetX="-40", $offsetY="-20")
    UpdateRelStyle(db, db2, $offsetY="-10")

`
)

func read(t *testing.T, text string) c4.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(c4.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a C4 diagram", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d c4.Diagram, width int) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := outline.Medium(face)
	m.MaxWidth = width
	s, err := d.Arrange(t.Context(), m, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func rows(t *testing.T, d c4.Diagram, width int) string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(drawn.Lines, "\n")
}

func cover(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func holds(outer, inner diagram.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

// before reports whether each box ends before the next one starts, from left to right.
func before(t *testing.T, s diagram.Scene, ids ...string) bool {
	t.Helper()
	nodes := s.Nodes()
	for i, id := range ids[1:] {
		if a, b := nodes[ids[i]], nodes[id]; a.Width == 0 || b.Width == 0 || a.X+a.Width > b.X {
			return false
		}
	}
	return true
}

// above reports whether each box ends before the next one starts, from top to bottom.
func above(t *testing.T, s diagram.Scene, ids ...string) bool {
	t.Helper()
	nodes := s.Nodes()
	for i, id := range ids[1:] {
		if a, b := nodes[ids[i]], nodes[id]; a.Width == 0 || b.Width == 0 || a.Y+a.Height > b.Y {
			return false
		}
	}
	return true
}

func textsOf(s diagram.Scene, owner string) string {
	var all []string
	for _, x := range s.Texts {
		if x.Owner == owner {
			all = append(all, strings.Join(x.Lines, " "))
		}
	}
	return strings.Join(all, " ")
}

func lineOf(t *testing.T, s diagram.Scene, id string) diagram.Line {
	t.Helper()
	for _, l := range s.Lines {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("no line has the ID %q", id)
	return diagram.Line{}
}

func TestTextBecomesADiagram(t *testing.T) {
	a, b := c4.Element{ID: "a", Label: "A"}, c4.Element{ID: "b", Label: "B"}
	for name, c := range map[string]struct {
		text string
		want c4.Diagram
	}{
		"kinds": {"C4Component\nPerson(p,P)\nSystemDb_Ext(s, \"S\", \"about\")\nContainerQueue(c, C, Go, does)\nComponent_Ext(o, O)", c4.Diagram{
			Elements: []c4.Element{
				{ID: "p", Label: "P"},
				{ID: "s", Label: "S", Description: "about", Kind: c4.System, Form: c4.Database, External: true},
				{ID: "c", Label: "C", Technology: "Go", Description: "does", Kind: c4.Container, Form: c4.Queue},
				{ID: "o", Label: "O", Kind: c4.Component, External: true},
			},
		}},
		"boundaries": {"C4Container\nNode(n, N, \"Linux\", \"runs\")\n{\nPerson(a, A)\nBoundary(i, I) { %% inner\nPerson(b, B) }\n}", c4.Diagram{
			Boundaries: []c4.Boundary{{
				ID: "n", Label: "N", Type: "Linux", Description: "runs", Elements: []c4.Element{a},
				Boundaries: []c4.Boundary{{ID: "i", Label: "I", Type: "system", Elements: []c4.Element{b}}},
			}},
		}},
		"names and places of arguments": {"C4Dynamic\nPerson(a, , \"one\n  two\", $label=\"x<br/>y\", $link=\"z\")\nUpdateLayoutConfig(\"3\", $c4BoundaryInRow=\"1\")", c4.Diagram{
			Numbered: true, ElementsInRow: 3, BoundariesInRow: 1, Elements: []c4.Element{{ID: "a", Label: "x\ny", Description: "one two"}},
		}},
		"relations": {"C4Context\nPerson(a, A)\nPerson(b, B)\nRelIndex(7, a, b, x, Go, more)\nRel_Back(a, b, \"\")\nBiRel(b, b, z)\nUpdateRelStyle(a, b, red)", c4.Diagram{
			Elements: []c4.Element{a, b},
			Relations: []c4.Relation{
				{From: "a", To: "b", Label: "x", Technology: "Go", Description: "more", Style: diagram.Style{Text: diagram.RGB(255, 0, 0)}},
				{From: "a", To: "b", Arrows: c4.Backward, Style: diagram.Style{Text: diagram.RGB(255, 0, 0)}},
				{From: "b", To: "b", Label: "z", Arrows: c4.Both},
			},
		}},
		"settings": {"---\ntitle: T\nconfig:\n  c4:\n    wrap: false\n    c4ShapeInRow: 2\n    c4BoundaryInRow: 5\n---\nC4Context\nUpdateLayoutConfig($c4ShapeInRow=\"6\")", c4.Diagram{
			Title: "T", ElementsInRow: 6, BoundariesInRow: 5,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"unknown statement":        {"C4Context\n Persona(a, A)\n", 2, 2, mermaid.Syntax},
		"layout statement":         {"C4Context\nLay_U(a, b)\n", 2, 1, mermaid.Unsupported},
		"tag":                      {"C4Context\nAddElementTag(x)\n", 2, 1, mermaid.Unsupported},
		"direction":                {"C4Context\ndirection LR\n", 2, 1, mermaid.Unsupported},
		"open brackets":            {"C4Context\nPerson(a, A\n", 2, 12, mermaid.Syntax},
		"open quotes":              {"C4Context\nPerson(a, \"A)\nPerson(b, B)\n", 2, 11, mermaid.Syntax},
		"no label":                 {"C4Context\nPerson(a)\n", 2, 9, mermaid.Syntax},
		"empty ID":                 {"C4Context\nPerson(\"\", A)\n", 2, 8, mermaid.Syntax},
		"too many arguments":       {"C4Context\nEnterprise_Boundary(a, A, b, c, d, e) {\n", 2, 36, mermaid.Syntax},
		"unknown argument":         {"C4Context\nPerson(a, A, $techn=\"Go\")\n", 2, 14, mermaid.Unsupported},
		"argument without quotes":  {"C4Context\nPerson(a, A, $descr=Go)\n", 2, 21, mermaid.Syntax},
		"technology in a style":    {"C4Context\nPerson(a, A)\nUpdateElementStyle(a, $techn=\"Go\")\n", 3, 23, mermaid.Unsupported},
		"two statements in a line": {"C4Context\nPerson(a, A) Person(b, B)\n", 2, 14, mermaid.Syntax},
		"ID used twice":            {"C4Context\nPerson(a, A)\nSystem(a, B)\n", 3, 8, mermaid.Unsupported},
		"unknown start":            {"C4Context\nPerson(a, A)\nRel(x, a, \"\")\n", 3, 5, mermaid.Syntax},
		"unknown end":              {"C4Context\nPerson(a, A)\nRel(a, x, \"\")\n", 3, 8, mermaid.Syntax},
		"boundary without a brace": {"C4Context\nBoundary(b, B)\nPerson(a, A)\n", 3, 1, mermaid.Syntax},
		"boundary at the end":      {"C4Context\n  Boundary(b, B)\n", 2, 3, mermaid.Syntax},
		"open boundary":            {"C4Context\nBoundary(b, B) {\nPerson(a, A)\n", 2, 1, mermaid.Syntax},
		"empty boundary":           {"C4Context\nBoundary(b, B) {\n}\n", 3, 1, mermaid.Syntax},
		"brace too many":           {"C4Context\nPerson(a, A) }\n", 2, 14, mermaid.Syntax},
		"no elements in a row":     {"C4Context\nUpdateLayoutConfig(2, 0)\n", 2, 23, mermaid.Syntax},
		"unknown setting":          {"---\nconfig:\n  c4:\n    rows: 3\n---\nC4Context\n", 4, 5, mermaid.Unsupported},
		"wrong setting":            {"---\nconfig:\n  c4:\n    c4ShapeInRow: x\n---\nC4Context\n", 4, 5, mermaid.Unsupported},
		"text after the kind":      {"C4Context Person(a, A)\n", 1, 11, mermaid.Syntax},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != c.line || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line %d, column %d", err, c.reason, c.line, c.column)
			}
		})
	}
}

func TestStyleWithoutEffectIsIgnoredWithItsPlace(t *testing.T) {
	text := "C4Context\nPerson(a, A)\nUpdateElementStyle(a, $bgColor=\"nocolor\", $fontColor=\"red\")\nUpdateRelStyle(a, a, red)\nUpdateElementStyle(x, red)\n"
	themed, err := mermaid.Parse(text, mermaid.Options{})
	ignored, ok := errors.AsType[*mermaid.IgnoredError](err)
	if !ok {
		t.Fatalf("got error %v, want a *mermaid.IgnoredError", err)
	}
	var places [][2]int
	for _, s := range ignored.Settings {
		places = append(places, [2]int{s.Line, s.Column})
	}
	if want := [][2]int{{3, 33}, {4, 1}, {5, 1}}; !reflect.DeepEqual(places, want) {
		t.Errorf("got the places %v, want %v", places, want)
	}
	want := c4.Diagram{Elements: []c4.Element{{ID: "a", Label: "A", Style: diagram.Style{Text: diagram.RGB(255, 0, 0)}}}}
	if !reflect.DeepEqual(themed.Diagram, want) {
		t.Errorf("got %+v, want %+v", themed.Diagram, want)
	}
}

func TestInvalidDiagramIsRefused(t *testing.T) {
	a := c4.Element{ID: "a"}
	for name, c := range map[string]struct {
		d  c4.Diagram
		id string
	}{
		"kind":            {c4.Diagram{Elements: []c4.Element{{ID: "a", Kind: 9}}}, "a"},
		"form":            {c4.Diagram{Elements: []c4.Element{{ID: "a", Kind: c4.System, Form: 9}}}, "a"},
		"person as store": {c4.Diagram{Elements: []c4.Element{{ID: "a", Form: c4.Database}}}, "a"},
		"arrows":          {c4.Diagram{Elements: []c4.Element{a}, Relations: []c4.Relation{{ID: "r", From: "a", To: "a", Arrows: 9}}}, "r"},
		"ID used twice":   {c4.Diagram{Elements: []c4.Element{a}, Boundaries: []c4.Boundary{{ID: "a"}}}, "a"},
		"unknown end":     {c4.Diagram{Elements: []c4.Element{a}, Relations: []c4.Relation{{From: "a", To: "b"}}}, "a->b"},
		"row":             {c4.Diagram{ElementsInRow: -1}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func TestLargeDiagramIsRefused(t *testing.T) {
	many := make([]c4.Element, 5001)
	for i := range many {
		many[i].ID = fmt.Sprint(i)
	}
	var deep []c4.Boundary
	for i := range 101 {
		deep = []c4.Boundary{{ID: fmt.Sprint("b", i), Boundaries: deep}}
	}
	for name, c := range map[string]struct {
		d    c4.Diagram
		want diagram.Quantity
	}{
		"elements":  {c4.Diagram{Elements: many}, diagram.Elements},
		"levels":    {c4.Diagram{Boundaries: deep}, diagram.Levels},
		"relations": {c4.Diagram{Relations: make([]c4.Relation, 5001)}, diagram.Edges},
	} {
		_, err := svg.Render(t.Context(), c.d, svg.Options{})
		if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != c.want {
			t.Errorf("%s: got error %v, want a *diagram.LimitError for %v", name, err, c.want)
		}
	}
	text := "C4Context\n"
	for i := range 101 {
		text += fmt.Sprintf("Boundary(b%d, B) {\n", i)
	}
	_, err := mermaid.Parse(text, mermaid.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Levels {
		t.Errorf("got error %v, want a *diagram.LimitError for the levels", err)
	}
}

func TestStepsHaveNumbers(t *testing.T) {
	s := image(t, read(t, steps), 0)
	n := s.Nodes()
	if !before(t, s, "c4", "c1") || !above(t, s, "c4", "b") || !above(t, s, "c1", "b") || !before(t, s, "c3", "c2") {
		t.Errorf("got the boxes %v", n)
	}
	for id, inside := range map[string]bool{"c3": true, "c2": true, "c4": false, "c1": false} {
		if holds(n["b"], n[id]) != inside {
			t.Errorf("%q at %v and the boundary at %v", id, n[id], n["b"])
		}
	}
	for id, start := range map[string]string{"c1->c2": "1: Submits", "c2->c3": "2: Calls", "c3->c4": "3: select"} {
		if got := textsOf(s, id); !strings.HasPrefix(got, start) {
			t.Errorf("the text of %s is %q, want one that starts with %q", id, got, start)
		}
	}
	if got := textsOf(image(t, read(t, containers), 0), "customer->web_app"); got != "Uses [HTTPS]" {
		t.Errorf("a relation outside of C4Dynamic has the text %q", got)
	}
}

func TestStatementsFillRows(t *testing.T) {
	s := image(t, read(t, context1), 0)
	n := s.Nodes()
	if !before(t, s, "customerA", "customerB", "customerC") || !before(t, s, "customerD", "SystemAA") || !above(t, s, "customerA", "customerD") {
		t.Errorf("got the boxes %v", n)
	}
	if !holds(n["b0"], n["b1"]) || !holds(n["b1"], n["b2"]) || !holds(n["b1"], n["b3"]) || !above(t, s, "b2", "b3") {
		t.Errorf("got the boundaries %v", n)
	}
	if line := lineOf(t, s, "customerA->SystemAA"); line.Tail != diagram.ArrowMarker || line.Head != diagram.ArrowMarker {
		t.Errorf("the relation in both directions has the ends %v and %v", line.Tail, line.Head)
	}
	if got := textsOf(s, "SystemE"); !strings.HasPrefix(got, "«external system database» Mainframe Banking System Stores") {
		t.Errorf("SystemE has the text %q", got)
	}

	s = image(t, read(t, containers), 0)
	if !before(t, s, "email_system", "customer", "banking_system") || !above(t, s, "banking_system", "c1") ||
		!before(t, s, "spa", "mobile_app", "web_app", "database") || !above(t, s, "spa", "backend_api") {
		t.Errorf("got the boxes %v", s.Nodes())
	}
	if line := lineOf(t, s, "database->backend_api"); line.Tail != diagram.ArrowMarker || line.Head != diagram.NoMarker {
		t.Errorf("the relation back has the ends %v and %v", line.Tail, line.Head)
	}
}

func TestRowCanHoldAnyNumber(t *testing.T) {
	d := c4.Diagram{
		ElementsInRow: math.MaxInt, BoundariesInRow: math.MaxInt,
		Elements:   []c4.Element{{ID: "a"}, {ID: "b"}},
		Boundaries: []c4.Boundary{{ID: "c", Elements: []c4.Element{{ID: "d"}, {ID: "e"}}}},
	}
	for _, width := range []int{0, 100} {
		if s := image(t, d, width); !above(t, s, "a", "c") || !holds(s.Nodes()["c"], s.Nodes()["e"]) {
			t.Errorf("got the boxes %v", s.Nodes())
		}
	}
}

func TestNarrowMediumGetsShorterRows(t *testing.T) {
	d := read(t, containers)
	for _, width := range []int{1000, 700, 400} {
		if s := image(t, d, width); s.Size.Width > width {
			t.Errorf("the drawing for the width %d is %d wide", width, s.Size.Width)
		}
	}
	if s := image(t, d, 700); s.Nodes()["spa"].Y == s.Nodes()["database"].Y {
		t.Error("four elements stand in one row in a narrow drawing")
	}
}

// mixed has relations between boundaries, inside them, to what holds them and to themselves.
const mixed = `C4Deployment
title A mixed diagram
Person(p, "Reader", "Reads a rather long description of what this person does all day")
SystemQueue_Ext(q, "Jobs")
Node(n1, "Machine", "Linux", "A place with a long description of its own") {
  Container(a, "First", "Go", "Works")
  ContainerDb(b, "Second")
  Node(n2, "Inside") {
    ComponentQueue(c, "Third", "NATS", "Moves")
    Component(d, "Fourth")
    Component(e, "Fifth")
  }
}
Boundary(n3, "Other") {
  Rel(p, n1, "Opens the whole machine", "HTTPS", "and more")
}
Rel(a, b, "Reads")
Rel(a, b, "Writes")
Rel(b, a, "Answers")
Rel(c, n1, "Tells")
Rel(d, d, "Repeats")
BiRel(n2, n3, "Copies")
Rel(q, e, "Starts")
Rel(e, p, "")
`

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for name, d := range map[string]c4.Diagram{
		"context":      read(t, context1),
		"contextAgain": read(t, contextAgain),
		"containers":   read(t, containers),
		"components":   read(t, components),
		"steps":        read(t, steps),
		"deployment":   read(t, deployment),
		"mixed":        read(t, mixed), "empty": {Title: "Nothing"}, "empty boundary": {Boundaries: []c4.Boundary{{ID: "b"}}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 300, 700} {
				s := image(t, d, width)
				if width == 0 && len(s.Defects) > 0 {
					t.Errorf("got the defects %v, want none", s.Defects)
				}
				checkInside(t, s)
				if !reflect.DeepEqual(image(t, d, width), s) {
					t.Error("a second drawing differs")
				}
			}
		})
	}
}
func checkInside(t *testing.T, s diagram.Scene) {
	t.Helper()
	size, rects := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}, s.Nodes()
	for i, b := range s.Boxes {
		if !holds(size, b.Rect) || b.Parent != "" && !holds(rects[b.Parent], b.Rect) {
			t.Errorf("%q at %v is outside of the drawing %v or of its container %v", b.ID, b.Rect, s.Size, rects[b.Parent])
		}
		for _, o := range s.Boxes[i+1:] {
			if b.Parent == o.Parent && cover(b.Rect, o.Rect) {
				t.Errorf("%q at %v covers %q at %v", b.ID, b.Rect, o.ID, o.Rect)
			}
		}
	}
	for i, x := range s.Texts {
		if box, owned := rects[x.Owner]; !holds(size, x.Rect) || owned && !holds(box, x.Rect) {
			t.Errorf("%q at %v is outside of the drawing or of its box", x.Lines, x.Rect)
		}
		for _, o := range s.Texts[i+1:] {
			if cover(x.Rect, o.Rect) {
				t.Errorf("%q covers %q", x.Lines, o.Lines)
			}
		}
	}
	for _, l := range s.Lines {
		for _, p := range l.Points {
			if p.X < 0 || p.Y < 0 || p.X > s.Size.Width || p.Y > s.Size.Height {
				t.Errorf("the line %q goes to %v, outside %v", l.ID, p, s.Size)
			}
		}
	}
}

func TestEveryTextIsInTheOutputs(t *testing.T) {
	d := read(t, mixed)
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{
		"mixed", "«person»", "Reader", "description", "queue»", "Jobs", "Machine", "[Linux]", "place", "[Go]", "database»", "Inside", "[NATS]",
		"[node]", "Other", "[system]", "Opens", "[HTTPS]", "more", "Reads", "Writes", "Answers", "Tells", "Repeats", "Copies", "Starts",
	} {
		for name, shown := range map[string]string{"SVG": string(page.Data), "terminal": rows(t, d, 0), "narrow terminal": rows(t, d, 60)} {
			if !strings.Contains(shown, word) {
				t.Errorf("%q is missing in the %s", word, name)
			}
		}
	}
}

func TestTerminalShowsTheSamePicture(t *testing.T) {
	want := strings.Join([]string{
		"╭──────────╮",
		"│ «person» │",
		"│  Reader  │◀──┐",
		"╰──────────╯   │",
		"               │",
		"            1: Looks",
		"               │",
		"               │",
		"               │",
		"┌──────────────┼───────────────┐",
		"│ Shop         │               │",
		"│ [system]     │               │",
		"│              ▼               │",
		"│  ┌────────────────────────┐  │",
		"│  │ ⌭ «container database» │  │",
		"│  │         Books          │  │",
		"│  │         [SQL]          │  │",
		"│  └────────────────────────┘  │",
		"│                              │",
		"└──────────────────────────────┘",
	}, "\n")
	d := read(t, "C4Dynamic\nPerson(p, Reader)\nSystem_Boundary(b, Shop) {\nContainerDb(d, Books, SQL)\n}\nBiRel(p, d, Looks)")
	if got := rows(t, d, 0); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, read(t, mixed), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestDiagramIsDrawnConcurrently(t *testing.T) {
	d := read(t, mixed)
	want := rows(t, d, 0)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			drawn, err := terminal.Render(t.Context(), d, terminal.Options{})
			if err != nil || strings.Join(drawn.Lines, "\n") != want {
				t.Errorf("a concurrent drawing differs, with error %v", err)
			}
		})
	}
	all.Wait()
}

func TestPersonHasAHeadAboveTheCard(t *testing.T) {
	d := read(t, "C4Context\nPerson(reader, Reader)\nPerson_Ext(guest, Guest)\nSystem(app, Library)\nRel(reader, app, Uses)\n")
	s := image(t, d, 0)
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	pic := outline.Draw(s, face)
	for _, id := range []string{"reader", "guest"} {
		var marks []outline.Mark
		for _, e := range pic.Elements {
			if e.ID == id {
				marks = e.Marks
			}
		}
		if len(marks) != 2 {
			t.Fatalf("%s has %d shapes, want head and card", id, len(marks))
		}
		r := s.Nodes()[id]
		for _, label := range s.Texts {
			if label.Owner == id && label.Rect.Y < r.Y+diagram.C4HeadDiameter {
				t.Errorf("%q overlaps the head", label.Lines)
			}
		}
	}
}
