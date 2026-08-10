"use server";

import { apiPost, ApiError } from "@/lib/api/client";
import {
  contactFormSchema,
  contactResponseSchema,
  type ContactFormValues,
} from "@/lib/schemas";

/**
 * The contact-form Server Action.
 *
 * A Server Action rather than a client fetch to the API, for three reasons:
 *
 *  1. The browser never learns the API's address. NEXT_PUBLIC_API_URL exists for
 *     other things, but this write goes over the internal network, which means the
 *     contact endpoint is not reachable from a visitor's browser at all — one fewer
 *     unauthenticated write surface exposed publicly.
 *  2. It works without JavaScript. React wires the action to the form's native submit,
 *     so a visitor with a blocked bundle can still send a message.
 *  3. Next's Server Action endpoint carries its own origin check, which is CSRF
 *     protection this form would otherwise need to implement.
 */

export type ContactState = {
  status: "idle" | "success" | "error";
  message?: string;
  /** Per-field errors, keyed by field name, for inline display. */
  fieldErrors?: Partial<Record<keyof ContactFormValues, string>>;
};

export async function submitContact(
  _previous: ContactState,
  formData: FormData,
): Promise<ContactState> {
  const raw = {
    name: str(formData.get("name")),
    email: str(formData.get("email")),
    subject: str(formData.get("subject")),
    message: str(formData.get("message")),
    company: str(formData.get("company")),
    budget: str(formData.get("budget")),
    website: str(formData.get("website")),
  };

  /**
   * Validated server-side even though the client validates too.
   *
   * The client copy exists for instant feedback; this one is the copy that actually
   * enforces anything, because a client check is a courtesy to honest users and no
   * obstacle at all to anyone posting directly to the action endpoint.
   */
  const parsed = contactFormSchema.safeParse(raw);
  if (!parsed.success) {
    const fieldErrors: ContactState["fieldErrors"] = {};
    for (const issue of parsed.error.issues) {
      const field = issue.path[0];
      if (typeof field === "string" && !(field in fieldErrors)) {
        // First error per field only. Showing three messages under one input is
        // noise — fix the first and the rest usually go with it.
        fieldErrors[field as keyof ContactFormValues] = issue.message;
      }
    }
    return {
      status: "error",
      message: "Please check the highlighted fields.",
      fieldErrors,
    };
  }

  /**
   * The honeypot, checked before the API call.
   *
   * Returns SUCCESS, not an error. Telling the bot's author which field is the trap
   * means they stop filling it and the trap stops working. A bot that believes it
   * succeeded goes away; nothing is sent and nothing is stored.
   */
  if (parsed.data.website) {
    return {
      status: "success",
      message: "Thanks — your message has been received. I'll reply as soon as I can.",
    };
  }

  try {
    const response = await apiPost(
      "/contact",
      {
        name: parsed.data.name,
        email: parsed.data.email,
        subject: parsed.data.subject ?? "",
        message: parsed.data.message,
        company: parsed.data.company ?? "",
        budget: parsed.data.budget ?? "",
      },
      contactResponseSchema,
    );

    return { status: "success", message: response.message };
  } catch (error) {
    if (error instanceof ApiError) {
      // The API's per-field errors are surfaced verbatim. It validates more than the
      // client does — a body length the client permitted, an address its shape check
      // accepted — and its message names the actual field.
      if (error.isValidation && error.details.length > 0) {
        const fieldErrors: ContactState["fieldErrors"] = {};
        for (const detail of error.details) {
          fieldErrors[detail.field as keyof ContactFormValues] = detail.message;
        }
        return { status: "error", message: error.message, fieldErrors };
      }

      if (error.isRateLimited) {
        return {
          status: "error",
          message:
            "You've sent several messages recently. Please try again a little later, or email me directly.",
        };
      }

      /**
       * Anything else gets a generic message plus the request ID.
       *
       * The ID is the point: the API logged the same value, so a visitor who reports
       * "it failed" with that string turns an unreproducible bug into one grep. The
       * underlying error text is deliberately not shown — it can carry internal
       * hostnames and schema detail.
       */
      return {
        status: "error",
        message: error.requestId
          ? `Something went wrong sending your message. Please email me directly — reference ${error.requestId}.`
          : "Something went wrong sending your message. Please email me directly.",
      };
    }

    // A non-ApiError means a bug in this action rather than a rejected request. Rethrow
    // so it reaches the error boundary and the logs, instead of being reported to the
    // visitor as their mistake.
    throw error;
  }
}

/** FormData values are `string | File`; only strings are expected here. */
function str(value: FormDataEntryValue | null): string {
  return typeof value === "string" ? value : "";
}
