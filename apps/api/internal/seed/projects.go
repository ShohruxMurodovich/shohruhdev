package seed

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ProjectSeed is a project plus the slug of the category it belongs to.
//
// The category is referenced by slug rather than ID because IDs are generated at
// seed time; resolving by slug is what lets the seed run against an existing
// database without knowing what UUIDs it already contains.
type ProjectSeed struct {
	CategorySlug string
	Project      domain.Project
}

// Projects is the portfolio.
//
// Eight entries, each one a system named in the résumé, with the metrics the résumé
// states. Two deliberate omissions:
//
//   - The Kasbiy-Talim.uz integration is a METRIC on Proctoring.uz, not a project of
//     its own. It is an API integration between two existing systems; presenting it
//     as a ninth product would pad the list with something that is not a product.
//
//   - The three public GitHub repositories are not here. They surface on /opensource
//     from the GitHub API, where their star counts, languages and last-pushed dates
//     stay current. Copying them into the database would produce a second, slowly
//     rotting version of data that already has a live source.
//
// LiveURL is empty on every entry. Proctoring.uz, Hujjat.uz and eduni.uz are real
// product names from the résumé, but a link is a claim that the URL resolves — and
// several of these systems are internal or behind institutional login. A dead link
// on a portfolio is worse than no link, so these stay empty until confirmed.
var Projects = []ProjectSeed{
	{
		CategorySlug: "fintech",
		Project: domain.Project{
			Slug:    "citi-fuel-billing-crm",
			Title:   "Citi Fuel — Billing & CRM Platform",
			Summary: "In-house billing and customer-service platform for a US fuel-card operator, replacing Zoho CRM. React + TypeScript front end, Python and Node.js services, and an LLM copilot that answers questions over corporate data in plain English.",

			Problem: "Billing and customer service ran on Zoho CRM plus manual spreadsheet work. " +
				"Operators re-keyed transaction data by hand, daily reconciliation against the " +
				"EFS and WEX fuel-card networks left discrepancies that had to be chased " +
				"individually, and every analytics question needed someone who could write SQL.",

			Solution: "An in-house platform on PostgreSQL, built in three layers.\n\n" +
				"**Backend services** in Python and Node.js: REST APIs, the billing business " +
				"logic, and integrations with the EFS/WEX fuel-card networks, bank statement " +
				"feeds and payment providers — which is what removed the manual re-keying.\n\n" +
				"**Python ETL pipelines** that ingest transactions, ACH and card refunds and " +
				"money codes, then match them automatically. Daily reconciliation " +
				"discrepancies went to near zero.\n\n" +
				"**An LLM-based AI copilot inside the CRM** that answers natural-language " +
				"questions over corporate data, suggests transaction matches, and generates " +
				"SQL analytics without anyone hand-writing a query. This is the part that " +
				"changed how the customer-service team works rather than just making it faster.",

			Challenges: "Fuel-card reconciliation is unforgiving: a transaction can arrive from " +
				"the card network, the bank feed and the payment provider at different times " +
				"and in different shapes, and a match that is merely plausible is worse than " +
				"no match at all.\n\n" +
				"The copilot had the harder version of the same problem. An LLM that generates " +
				"SQL over financial data has to be constrained so that a confidently wrong " +
				"answer cannot be mistaken for a correct one — which makes the interesting " +
				"engineering the boundary around the model, not the prompt.",

			Architecture: "React + TypeScript SPA · Node.js and Python REST services · " +
				"PostgreSQL · WebSocket for live updates · Python ETL workers · " +
				"LLM API with retrieval over corporate data",

			Role:    "Full Stack Developer",
			Company: "Citi Fuel (Staff Atlantic LLC)",
			TechStack: []string{
				"React", "TypeScript", "Python", "Node.js", "PostgreSQL",
				"WebSocket", "LLM APIs", "RAG", "ETL", "REST",
			},
			Metrics: []domain.ProjectMetric{
				{Label: "Manual data entry", Value: "−60%", Icon: "keyboard"},
				{Label: "Reconciliation discrepancies", Value: "≈0 daily", Icon: "scale"},
				{Label: "Analytics without SQL", Value: "Natural language", Icon: "sparkles"},
				{Label: "Page reloads for operators", Value: "Eliminated", Icon: "refresh-cw"},
			},
			Status:    domain.ProjectPublished,
			Featured:  true,
			SortOrder: 0,
			StartedAt: ptr(month(2026, time.March)),
			EndedAt:   nil,
		},
	},
	{
		CategorySlug: "edtech",
		Project: domain.Project{
			Slug:    "proctoring-uz",
			Title:   "Proctoring.uz — Online Examination & Invigilation",
			Summary: "Remote examination platform with Face-ID identity verification and real-time invigilation, rebuilt from scratch to carry 10,000+ concurrent exam sessions.",

			Problem: "The existing system could not carry the concurrency real examination " +
				"periods produce — every institution runs exams in the same few weeks — and it " +
				"had no way to establish that the person sitting an exam was the person " +
				"enrolled in it. For a platform issuing results that matter, both are " +
				"disqualifying.",

			Solution: "The core system logic was rewritten from scratch, with Face-ID identity " +
				"verification at session start.\n\n" +
				"Real-time invigilation runs during the exam: camera and microphone " +
				"monitoring, tab-switch detection, and suspicious-activity logging. Live " +
				"streams and stored recordings are AES-encrypted — exam footage is biometric " +
				"data about students, and it is regulated as such.\n\n" +
				"Throughput came from tuning rather than from adding hardware: request " +
				"timeouts, connection pooling and audit logging.",

			Challenges: "Concurrency here is not smooth. Load is near zero for weeks, then every " +
				"institution starts exams within the same hour, so the system has to absorb a " +
				"step change rather than a ramp.\n\n" +
				"Encryption made it harder. Live video has to be encrypted in flight and at " +
				"rest without adding latency that a student would experience as a stutter — " +
				"and a stutter during an invigilated exam reads as a connection problem, which " +
				"means a support ticket and a disputed result.",

			Architecture: "Vue front end · Node.js services · PostgreSQL · WebSocket for live " +
				"invigilation · Face-ID verification · AES encryption on streams and stored " +
				"recordings · API integration with Kasbiy-Talim.uz",

			Role:    "Full Stack Developer",
			Company: "REALSOFT",
			TechStack: []string{
				"Vue.js", "Node.js", "PostgreSQL", "WebSocket", "REST", "Docker",
			},
			Metrics: []domain.ProjectMetric{
				{Label: "Concurrent exam sessions", Value: "10,000+", Icon: "users"},
				{Label: "Exam violations", Value: "−70%", Icon: "shield-check"},
				{Label: "Server response time", Value: "−35%", Icon: "gauge"},
				// The Kasbiy-Talim.uz integration lives here, as the metric it is,
				// rather than as a project of its own.
				{Label: "Students with one-click launch", Value: "50,000+", Icon: "graduation-cap"},
			},
			Status:    domain.ProjectPublished,
			Featured:  true,
			SortOrder: 1,
			StartedAt: ptr(month(2024, time.February)),
			EndedAt:   ptr(month(2026, time.March)),
		},
	},
	{
		CategorySlug: "saas",
		Project: domain.Project{
			Slug:    "bm-agency-saas",
			Title:   "BM-Agency — Full-Stack SaaS Product",
			Summary: "A SaaS product designed and built from scratch as sole architect, delivered on schedule in six months, alongside leading a team of three engineers.",

			Problem: "A product to build from nothing, on a six-month deadline, with a team that " +
				"did not exist yet. The engineering problem and the organisational one were the " +
				"same problem: architecture decisions had to be ones three engineers who had " +
				"not yet been hired could work inside.",

			Solution: "Sole architect on Vue / NestJS / PostgreSQL / Docker, chosen for a small " +
				"team's velocity — one language across the stack, one container story from " +
				"development to deployment.\n\n" +
				"Delivery practice was part of the build, not an afterthought: code-review " +
				"standards and Agile practices went in early, and the defect backlog fell ~40% " +
				"over the project. Team growth was hands-on — running technical interviews, " +
				"writing the specifications, planning sprint allocation.",

			Challenges: "Being sole architect and team lead at the same time means every " +
				"architectural shortcut is also a training problem. A decision that is fast for " +
				"one experienced engineer and opaque to three new ones is a bad decision even " +
				"when the code is good, which pushed the design consistently toward the " +
				"conventional option over the clever one.",

			Architecture: "Vue SPA · NestJS API · PostgreSQL · Docker · multi-tenant",

			Role:      "Engineering Team Lead — sole architect",
			Company:   "BM-Agency",
			TechStack: []string{"Vue.js", "NestJS", "PostgreSQL", "Docker", "TypeScript"},
			Metrics: []domain.ProjectMetric{
				{Label: "Delivered", Value: "6 months, on schedule", Icon: "calendar-check"},
				{Label: "Defect backlog", Value: "−40%", Icon: "bug"},
				{Label: "Team led", Value: "3 engineers", Icon: "users"},
				{Label: "Architecture", Value: "Sole architect", Icon: "compass"},
			},
			Status:    domain.ProjectPublished,
			Featured:  true,
			SortOrder: 2,
			StartedAt: ptr(month(2025, time.October)),
			EndedAt:   ptr(month(2026, time.March)),
		},
	},
	{
		CategorySlug: "fintech",
		Project: domain.Project{
			Slug:    "hujjat-uz",
			Title:   "Hujjat.uz — Digital Document Signing",
			Summary: "Document platform with E-IMZO integration, giving 15+ banks and organisations legally binding digital signatures.",

			Problem: "Documents that need a legally binding signature were leaving the digital " +
				"workflow to be printed, signed and scanned. For a bank, that is not an " +
				"inconvenience — it is a break in the audit trail.",

			Solution: "E-IMZO — Uzbekistan's national digital-signature infrastructure — " +
				"integrated into the document platform, so signing happens inside the workflow " +
				"and the resulting signature carries legal weight.",

			Challenges: "E-IMZO signing runs through a client-side cryptographic module holding " +
				"the user's key, so the browser is part of the trust chain. The integration has " +
				"to handle a signature that fails partway through without leaving a document in " +
				"a state where its status is ambiguous — and for a legal document, ambiguous " +
				"status is the failure mode that actually costs something.",

			Architecture: "Vue front end · Node.js services · PostgreSQL · E-IMZO client-side " +
				"signing integration",

			Role:      "Full Stack Developer",
			Company:   "REALSOFT",
			TechStack: []string{"Vue.js", "Node.js", "PostgreSQL", "REST", "E-IMZO"},
			Metrics: []domain.ProjectMetric{
				{Label: "Banks & organisations", Value: "15+", Icon: "landmark"},
				{Label: "Signatures", Value: "Legally binding", Icon: "file-signature"},
			},
			Status:    domain.ProjectPublished,
			Featured:  true,
			SortOrder: 3,
			StartedAt: ptr(month(2024, time.June)),
			EndedAt:   ptr(month(2026, time.March)),
		},
	},
	{
		CategorySlug: "enterprise",
		Project: domain.Project{
			Slug:    "smart-office",
			Title:   "Smart Office — Anonymous Employee Evaluation",
			Summary: "Encrypted anonymous employee-evaluation module inside an enterprise back-office suite, with a ~25% faster load from lazy loading.",

			Problem: "An employee evaluation is only useful if it is honest, and it is only " +
				"honest if the employee is confident it cannot be traced back to them. " +
				"Anonymity here is the feature, not a setting.",

			Solution: "An evaluation module with encryption applied so that responses cannot be " +
				"attributed to a respondent, inside the existing Smart Office suite. Lazy " +
				"loading cut module load time ~25%.",

			Challenges: "Anonymity and access control pull against each other. The system has to " +
				"know that a given employee is entitled to submit exactly one response, while " +
				"being unable to connect that employee to the response they submitted.",

			Architecture: "Vue front end · Node.js services · PostgreSQL · encrypted response " +
				"storage · lazy-loaded module bundles",

			Role:      "Full Stack Developer",
			Company:   "REALSOFT",
			TechStack: []string{"Vue.js", "Node.js", "PostgreSQL", "REST"},
			Metrics: []domain.ProjectMetric{
				{Label: "Module load time", Value: "−25%", Icon: "zap"},
				{Label: "Responses", Value: "Encrypted, anonymous", Icon: "lock"},
			},
			Status:    domain.ProjectPublished,
			Featured:  false,
			SortOrder: 4,
			StartedAt: ptr(month(2025, time.January)),
			EndedAt:   ptr(month(2026, time.March)),
		},
	},
	{
		CategorySlug: "enterprise",
		Project: domain.Project{
			Slug:    "travel-invest",
			Title:   "Travel-Invest — OAuth & Service Integration Layer",
			Summary: "Apple and Google OAuth sign-in plus a REST integration layer across five services.",

			Problem: "Sign-in friction on one side, and five separate services that each needed " +
				"talking to on the other — with no shared contract between them.",

			Solution: "Apple and Google OAuth for sign-in, removing the password step entirely, " +
				"and a REST integration layer presenting five services behind one consistent " +
				"interface.",

			Challenges: "Apple's Sign in with Apple is not Google's OAuth with different " +
				"endpoints. It returns the user's name exactly once — on first authorisation — " +
				"and never again, and it lets the user hide their real email behind a relay " +
				"address. Code written against Google's assumptions loses the user's name " +
				"permanently on the second sign-in.",

			Architecture: "Vue front end · Node.js integration services · Apple and Google " +
				"OAuth · five-service REST layer",

			Role:      "Full Stack Developer",
			Company:   "REALSOFT",
			TechStack: []string{"Vue.js", "Node.js", "REST", "OAuth"},
			Metrics: []domain.ProjectMetric{
				{Label: "Services integrated", Value: "5", Icon: "network"},
				{Label: "Sign-in", Value: "Apple + Google OAuth", Icon: "key-round"},
			},
			Status:    domain.ProjectPublished,
			Featured:  false,
			SortOrder: 5,
			StartedAt: ptr(month(2024, time.September)),
			EndedAt:   ptr(month(2025, time.June)),
		},
	},
	{
		CategorySlug: "edtech",
		Project: domain.Project{
			Slug:    "eduni-uz",
			Title:   "eduni.uz — Profi University E-Learning",
			Summary: "Vue 3 rebuild of the key user flows and REST integrations for a university platform serving 5,000+ active students, cutting front-end error volume ~30%.",

			Problem: "The platform's core user flows were generating a steady volume of " +
				"front-end errors for 5,000+ active students — the kind of failure that reaches " +
				"a support desk as \"the site is broken\" with no reproduction steps attached.",

			Solution: "The key user flows and their REST API integrations were rebuilt on Vue 3. " +
				"Front-end error volume fell ~30% over six months.\n\n" +
				"The team-level change mattered as much as the rebuild: linting standards and " +
				"component-reuse practices were introduced, which is what stopped the same " +
				"class of error from being reintroduced.",

			Challenges: "Rebuilding flows in a live platform that students depend on daily means " +
				"the rebuild has to be incremental. There is no window in an academic year " +
				"where nobody is using the site.",

			Architecture: "Vue 3 SPA · REST API integration · component library with enforced " +
				"linting",

			Role:      "Frontend Developer",
			Company:   "Progress Solution Technologies",
			TechStack: []string{"Vue.js", "JavaScript", "REST", "SCSS"},
			Metrics: []domain.ProjectMetric{
				{Label: "Front-end errors", Value: "−30% in 6 months", Icon: "bug-off"},
				{Label: "Active students", Value: "5,000+", Icon: "users"},
			},
			Status:    domain.ProjectPublished,
			Featured:  false,
			SortOrder: 6,
			StartedAt: ptr(month(2023, time.June)),
			EndedAt:   ptr(month(2024, time.May)),
		},
	},
	{
		CategorySlug: "fintech",
		Project: domain.Project{
			Slug:    "citi-fuel-etl-reconciliation",
			Title:   "Fuel-Card Reconciliation Pipelines",
			Summary: "Python ETL pipelines that ingest and automatically match transactions, ACH and card refunds and money codes across fuel-card networks, bank feeds and payment providers — taking daily discrepancies to near zero.",

			Problem: "A single fuel transaction shows up three times: once from the card network " +
				"(EFS or WEX), once in the bank statement feed, and once from the payment " +
				"provider. The three arrive at different times, in different formats, with " +
				"different identifiers. Reconciling them was daily manual work, and the " +
				"residual discrepancies had to be chased one at a time.",

			Solution: "Python ETL and ingest pipelines that load each feed and match records " +
				"automatically — transactions, ACH and card refunds, and money codes. Daily " +
				"reconciliation discrepancies went to near zero.",

			Challenges: "Automatic matching has an asymmetric cost. A missed match creates work " +
				"for a human; an incorrect match creates a wrong number in a financial report " +
				"that nobody is looking for. The matching rules therefore have to prefer " +
				"leaving a record unmatched over guessing, which means the pipeline is judged " +
				"on its false-positive rate rather than its coverage.",

			Architecture: "Python ETL workers · PostgreSQL · EFS/WEX network feeds · bank " +
				"statement ingest · payment-provider APIs",

			Role:      "Full Stack Developer",
			Company:   "Citi Fuel (Staff Atlantic LLC)",
			TechStack: []string{"Python", "PostgreSQL", "ETL", "REST"},
			Metrics: []domain.ProjectMetric{
				{Label: "Daily discrepancies", Value: "≈0", Icon: "scale"},
				{Label: "Feeds reconciled", Value: "Card, bank, provider", Icon: "git-merge"},
			},
			Status:    domain.ProjectPublished,
			Featured:  false,
			SortOrder: 7,
			StartedAt: ptr(month(2026, time.March)),
			EndedAt:   nil,
		},
	},
}
