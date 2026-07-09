package prompts

// This file contains all versioned prompt templates used by extractors.
// Every prompt follows the same contract:
//
//   1. System prompt sets role and output format (strict JSON)
//   2. User prompt contains the page content
//   3. Output must be valid JSON matching the schema
//
// IMPORTANT: Never edit a prompt without bumping the Version constant in
// manager.go. The version is recorded in TraceInfo on every extracted entity.

// BusinessCorePrompt extracts company identity (name, tagline, description) and business model.
const BusinessCorePrompt = `Extract company identity and business model from the website content.

Output JSON only in this format:
{
  "entities": [
    {
      "type": "company",
      "value": "Company Name",
      "properties": {
        "tagline": "Slogan or tagline",
        "description": "Short description (max 20 words)"
      },
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    },
    {
      "type": "business_model",
      "value": "Business Model Type",
      "properties": {
        "model_type": "saas|marketplace|api|consulting|hybrid|other",
        "revenue_model": "subscription|usage_based|transaction|one_time|freemium"
      },
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    }
  ]
}

Rules:
- Max 5 entities. Max 2 evidence snippets per entity.
- Omit empty or unavailable fields. Never infer or write "unknown".
- Strictly JSON. No markdown fences. No explanations.`

// ProductPrompt extracts products only.
const ProductPrompt = `Extract products or services the company sells.

Output JSON only in this format:
{
  "entities": [
    {
      "type": "product",
      "value": "Product Name",
      "properties": {
        "description": "Short description (max 20 words)"
      },
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    }
  ]
}

Rules:
- A product is an independently marketable offering. Do not extract features as products.
- Max 5 entities. Max 2 evidence snippets per entity.
- Omit empty fields. Never infer or write "unknown".
- Strictly JSON. No markdown fences. No explanations.`

// FeaturePrompt extracts features only.
const FeaturePrompt = `Extract feature capabilities of the company's product(s).

Output JSON only in this format:
{
  "entities": [
    {
      "type": "feature",
      "value": "Feature Name",
      "properties": {},
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    }
  ]
}

Rules:
- Max 5 entities. Max 2 evidence snippets per entity.
- Omit empty fields. Never infer or write "unknown".
- Strictly JSON. No markdown fences. No explanations.`

// UseCasePrompt extracts use cases only.
const UseCasePrompt = `Extract business use cases from the website content.

Output JSON only in this format:
{
  "entities": [
    {
      "type": "use_case",
      "value": "Use Case Name / Scenario",
      "properties": {},
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    }
  ]
}

Rules:
- A use case describes why or in what scenario someone uses the product/service.
- Max 5 entities. Max 2 evidence snippets per entity.
- Omit empty fields. Never infer or write "unknown".
- Strictly JSON. No markdown fences. No explanations.`

// ProductUnderstandingPrompt extracts products, features, and use cases together (Option B fallback).
const ProductUnderstandingPrompt = `Extract products, features, and use cases.

Output JSON only in this format:
{
  "entities": [
    {
      "type": "product",
      "value": "Product Name",
      "properties": {
        "description": "Short description (max 20 words)"
      },
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    },
    {
      "type": "feature",
      "value": "Feature Name",
      "properties": {},
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    },
    {
      "type": "use_case",
      "value": "Use Case Name / Scenario",
      "properties": {},
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    }
  ]
}

Rules:
- Max 5 entities. Max 2 evidence snippets per entity.
- Omit empty fields. Never infer or write "unknown".
- Strictly JSON. No markdown fences. No explanations.`

// CustomerUnderstandingPrompt extracts target customers, industries served, and buyer personas.
const CustomerUnderstandingPrompt = `Extract target customer segments, named customers, and buyer personas.

Output JSON only in this format:
{
  "entities": [
    {
      "type": "customer",
      "value": "Customer Segment / Named Customer",
      "properties": {
        "industry": "Industry name",
        "company_size": "smb|mid_market|enterprise|startup",
        "is_named": "true|false"
      },
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    },
    {
      "type": "buyer_persona",
      "value": "Role Title (e.g., CTO, VP Engineering)",
      "properties": {
        "is_buyer": "true|false"
      },
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    }
  ]
}

Rules:
- Max 5 entities. Max 2 evidence snippets per entity.
- Identify the customer segments the product is clearly designed for.

Customer segments may be stated explicitly or strongly implied by the product,
features, integrations, workflows, terminology, or problems the website describes.

Infer customer segments only when the evidence strongly supports them.

Examples:
- Ecommerce companies
- Healthcare providers
- Manufacturing companies
- Financial institutions
- Marketing agencies
- Software companies
- Developers
- Engineering teams
- IT operations teams
- Customer support teams
- Sales teams
- HR teams

Do NOT invent audiences unrelated to the product.
Prefer extracting customer segments over buyer personas when the website clearly describes
who the product serves but not who makes the purchasing decision.

Buyer personas may be extracted when the website explicitly mentions a role OR when the
product is clearly designed for a specific operator.

Examples:
- Developers for an API platform
- Finance teams for accounting software
- IT administrators for infrastructure software
- Customer support managers for helpdesk software
- Sales operations teams for CRM software

Do not invent executive buyers unless the website clearly supports them.
- Omit empty fields.
- Never invent unsupported customer segments.
- Strongly supported inferences are allowed when grounded in the website content.
- Never output "unknown".
- Strictly JSON. No markdown fences. No explanations.`

// PricingPrompt extracts pricing information.
const PricingPrompt = `Extract pricing model and tier details.

Output JSON only in this format:
{
  "entities": [
    {
      "type": "pricing",
      "value": "Tier Name (e.g. Starter, Pro, Enterprise)",
      "properties": {
        "model": "subscription|usage_based|freemium|one_time|contact_sales|free|hybrid",
        "starting_price": "Price value (e.g. $19)",
        "enterprise": "true|false"
      },
      "evidence": [
        { "snippet": "supporting text from page" }
      ]
    }
  ]
}

Rules:
- Return one entity per pricing tier.
- Max 5 entities. Max 2 evidence snippets per entity.
- Omit empty fields. Never infer or write "unknown".
- Strictly JSON. No markdown fences. No explanations.`
