"use client";

// Runs in the browser. It sends the form to /api/accounts through the Next.js
// proxy, then refreshes the page's server-rendered account list.

import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { accountTypes, parseFieldErrors, type FieldError } from "@/lib/accounts";

export function CreateAccountForm() {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<FieldError[]>([]);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    setPending(true);
    setMessage(null);
    setFieldErrors([]);

    try {
      const response = await fetch("/api/accounts", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: data.get("name"), type: data.get("type") }),
      });
      if (response.ok) {
        form.reset();
        setMessage("Account created.");
        router.refresh();
        return;
      }
      const errors = response.status === 422 ? parseFieldErrors(await response.json()) : [];
      setFieldErrors(errors);
      setMessage(errors.length > 0 ? "Check the details and try again." : "The account couldn't be created. Try again.");
    } catch {
      setMessage("The account couldn't be created. Check that the API is running.");
    } finally {
      setPending(false);
    }
  }

  const errorFor = (field: string) => fieldErrors.find((e) => e.field === field)?.reason;
  const nameError = errorFor("name");
  const typeError = errorFor("type");

  return (
    <form onSubmit={onSubmit} className="form" noValidate>
      <div className="field">
        <label htmlFor="name">Name</label>
        <input
          id="name"
          name="name"
          required
          maxLength={100}
          autoComplete="off"
          aria-invalid={nameError ? true : undefined}
          aria-describedby={nameError ? "name-error" : undefined}
        />
        {nameError && (
          <p id="name-error" className="field-error">
            {nameError}
          </p>
        )}
      </div>

      <div className="field">
        <label htmlFor="type">Type</label>
        <select
          id="type"
          name="type"
          defaultValue="current"
          aria-invalid={typeError ? true : undefined}
          aria-describedby={typeError ? "type-error" : undefined}
        >
          {Object.entries(accountTypes).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
        {typeError && (
          <p id="type-error" className="field-error">
            {typeError}
          </p>
        )}
      </div>

      <button type="submit" disabled={pending}>
        {pending ? "Creating…" : "Create account"}
      </button>
      <p role="status" className="form-message">
        {message}
      </p>
    </form>
  );
}
