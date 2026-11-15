// Shared by the visible /agents FAQ and its FAQPage JSON-LD.
import type { FaqItem } from './seo';

export const AGENTS_FAQ: FaqItem[] = [
  {
    question: 'Which option should I choose?',
    answer: 'Choose Chakri.site Assistant to work directly on the site with Pro. Choose MCP to connect an assistant you already use, such as Claude, ChatGPT, Codex or Cursor. Choose CLI to work from your terminal or give a local agent access to Chakri.site alongside your files.',
  },
  {
    question: 'Do I need Pro or an account to get started?',
    answer: 'The built-in Chakri.site Assistant is included in Pro and uses your signed-in account. Public job search, employer data and market figures through MCP or CLI need no Chakri.site account. Connect your account when you want to save jobs, update application stages or use your profile. Your external assistant may have its own subscription requirements.',
  },
  {
    question: 'How do I connect my account?',
    answer: 'For MCP, use the same server address for public search and personal tools. Approve OAuth in your browser when you connect your account. Codex uses codex mcp login Chakri.site; Claude Code uses claude mcp login Chakri.site or its /mcp authentication control. For the CLI, run Chakri.site auth login. The built-in assistant uses your existing Chakri.site sign-in.',
  },
  {
    question: 'Can my assistant submit applications for me?',
    answer: 'Saving a job or marking it applied updates your tracking board and does not submit anything to an employer. For automatic applications, connect with OAuth and enable “Let connected agents apply for me” under Account → Integrations → API keys. Then explicitly ask the assistant to prepare an application on a supported employer form. You review the prepared application before approving submission. Availability depends on your plan and allowance.',
  },
  {
    question: 'Does each option use the same tracking board?',
    answer: 'Yes. When connected to the same Chakri.site account, the built-in assistant, MCP and CLI save jobs and update stages on the same board you see on the website.',
  },
];
