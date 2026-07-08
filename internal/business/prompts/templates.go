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
const BusinessCorePrompt = `Objective: Extract company identity and business model from website content.

Schema:
{
  "entities": [
    {
      "type": "company",
      "value": "Company Name",
      "properties": {
        "description": "One-sentence description of what the company does",
        "tagline": "Company tagline or slogan",
        "founded": "Year founded (if mentioned)",
        "location": "Headquarters location (if mentioned)",
        "website": "Primary website URL"
      },
      "confidence": 95,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 95
        }
      ]
    },
    {
      "type": "business_model",
      "value": "Business Model Type",
      "properties": {
        "model_type": "saas|paas|iaas|marketplace|api|consulting|hybrid|other",
        "revenue_model": "subscription|usage_based|transaction|license|freemium|advertising",
        "deployment": "cloud|on_premise|hybrid|self_hosted",
        "target_market": "b2b|b2c|b2b2c|b2g"
      },
      "confidence": 75,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 75
        }
      ]
    }
  ],
  "relationships": [
    {
      "source_value": "Company Name",
      "source_type": "company",
      "target_value": "Business Model Type",
      "target_type": "business_model",
      "rel_type": "USES",
      "confidence": 75,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 75
        }
      ]
    }
  ]
}

Rules:
- Extract ONLY what is explicitly stated or strongly implied. Never invent information.
- Set confidence 0-100 based on evidence strength. If unclear, set below 50.
- "unknown" is acceptable; hallucination is forbidden.`

// ProductPrompt extracts products only.
const ProductPrompt = `Objective: Extract product entities and their details from website content.

Schema:
{
  "entities": [
    {
      "type": "product",
      "value": "Product Name",
      "properties": {
        "description": "What this product does",
        "category": "API|Platform|Tool|Service"
      },
      "confidence": 85,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 85
        }
      ]
    }
  ],
  "relationships": []
}

Rules:
- A product is independently marketable. Do not extract capabilities/features as products.
- Never invent information not explicitly supported.
- "unknown" is acceptable; hallucination is forbidden.`

// FeaturePrompt extracts features only.
const FeaturePrompt = `Objective: Extract feature capabilities from website content.

Schema:
{
  "entities": [
    {
      "type": "feature",
      "value": "Feature Name",
      "properties": {
        "description": "What this feature does",
        "category": "Feature category"
      },
      "confidence": 80,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 80
        }
      ]
    }
  ],
  "relationships": []
}

Rules:
- Extract capability features belonging to products.
- Never invent information.
- "unknown" is acceptable; hallucination is forbidden.`

// UseCasePrompt extracts use cases only.
const UseCasePrompt = `Objective: Extract business use cases from website content.

Schema:
{
  "entities": [
    {
      "type": "use_case",
      "value": "Use Case Name",
      "properties": {
        "description": "What this use case involves",
        "problem_solved": "The specific problem this addresses",
        "workflow": "Brief description of the workflow"
      },
      "confidence": 80,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 80
        }
      ]
    }
  ],
  "relationships": []
}

Rules:
- A use case describes why or in what scenario someone uses the company's services/products.
- Never invent information.
- "unknown" is acceptable; hallucination is forbidden.`

// ProductUnderstandingPrompt extracts products, features, and use cases together (Option B fallback).
const ProductUnderstandingPrompt = `Objective: Extract products, features, and use cases from website content.

Schema:
{
  "entities": [
    {
      "type": "product",
      "value": "Product Name",
      "properties": {
        "description": "What this product does",
        "category": "API|Platform|Tool|Service"
      },
      "confidence": 85,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 85
        }
      ]
    },
    {
      "type": "feature",
      "value": "Feature Name",
      "properties": {
        "description": "What this feature does",
        "category": "Feature category"
      },
      "confidence": 80,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 80
        }
      ]
    },
    {
      "type": "use_case",
      "value": "Use Case Name",
      "properties": {
        "description": "What this use case involves",
        "problem_solved": "The specific problem this addresses",
        "workflow": "Brief description of the workflow"
      },
      "confidence": 80,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 80
        }
      ]
    }
  ],
  "relationships": [
    {
      "source_value": "Company Name",
      "source_type": "company",
      "target_value": "Product Name",
      "target_type": "product",
      "rel_type": "OFFERS",
      "confidence": 90,
      "evidence": [{"page_url": "URL", "page_type": "type", "snippet": "text", "confidence": 90}]
    },
    {
      "source_value": "Product Name",
      "source_type": "product",
      "target_value": "Feature Name",
      "target_type": "feature",
      "rel_type": "CONTAINS",
      "confidence": 85,
      "evidence": [{"page_url": "URL", "page_type": "type", "snippet": "text", "confidence": 85}]
    },
    {
      "source_value": "Feature Name",
      "source_type": "feature",
      "target_value": "Use Case Name",
      "target_type": "use_case",
      "rel_type": "SUPPORTS",
      "confidence": 75,
      "evidence": [{"page_url": "URL", "page_type": "type", "snippet": "text", "confidence": 75}]
    }
  ]
}

Rules:
- A product is independently marketable. A feature is a capability within a product. Use cases describe WHY someone uses the product.
- Do NOT list products as features.
- Never invent information not explicitly supported.
- "unknown" is acceptable; hallucination is forbidden.`

// CustomerUnderstandingPrompt extracts target customers, industries served, and buyer personas.
const CustomerUnderstandingPrompt = `Objective: Extract target customers, industries served, and buyer personas.

Schema:
{
  "entities": [
    {
      "type": "customer",
      "value": "Customer Segment or Named Customer",
      "properties": {
        "segment_type": "industry|company_size|named_customer|use_case_segment",
        "industry": "Industry name if applicable",
        "company_size": "smb|mid_market|enterprise|startup",
        "is_named": "true if named customer, false if segment"
      },
      "confidence": 80,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 80
        }
      ]
    },
    {
      "type": "buyer_persona",
      "value": "Role Title (e.g., CTO, Engineering Manager)",
      "properties": {
        "department": "Engineering|Product|Sales|Marketing|Operations|Finance|Security|IT",
        "seniority": "c_level|vp|director|manager|individual_contributor",
        "is_buyer": "true if they make purchasing decisions",
        "is_user": "true if they use the product daily"
      },
      "confidence": 70,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "page type",
          "snippet": "Exact supporting text",
          "confidence": 70
        }
      ]
    }
  ],
  "relationships": [
    {
      "source_value": "Customer Segment",
      "source_type": "customer",
      "target_value": "Buyer Persona",
      "target_type": "buyer_persona",
      "rel_type": "HAS_BUYER",
      "confidence": 65,
      "evidence": [{"page_url": "URL", "page_type": "type", "snippet": "text", "confidence": 65}]
    }
  ]
}

Rules:
- REAL CUSTOMERS: Only extract customers/segments that pay for this product (logo walls, case studies, customer quotes). Do not extract showcase templates/examples.
- BUYER PERSONAS: Must be strictly evidence-backed. Do NOT invent/hallucinate personas. Reject outputs like 'Marketing Manager', 'CEO', 'Founder' unless they are explicitly supported by website evidence. Every persona must contain supporting evidence in the 'evidence' array.
- "unknown" is acceptable; hallucination is forbidden.`

// PricingPrompt extracts pricing information.
const PricingPrompt = `Objective: Extract pricing model and tier details.

Schema:
{
  "entities": [
    {
      "type": "pricing",
      "value": "Pricing Model Name (e.g., Subscription, Usage-Based)",
      "properties": {
        "model": "subscription|usage_based|freemium|one_time|contact_sales|free|hybrid",
        "currency": "USD or other if specified",
        "tiers": "Comma-separated tier names if found",
        "starting_price": "Lowest price point if found",
        "enterprise": "true if enterprise/custom pricing exists"
      },
      "confidence": 90,
      "evidence": [
        {
          "page_url": "URL where found",
          "page_type": "pricing",
          "snippet": "Exact pricing text",
          "confidence": 90
        }
      ]
    }
  ],
  "relationships": []
}

Rules:
- Extract actual prices only if they are publicly listed. Never guess pricing.
- If pricing says "Contact Sales" or "Custom", note that.
- "unknown" is acceptable; hallucination is forbidden.`
