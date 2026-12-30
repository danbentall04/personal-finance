"use client";

// Runs in the browser. It sends the form to /api/categories through the
// Next.js proxy, then refreshes the page's server-rendered list.

import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { parseFieldErrors, type FieldError } from "@/lib/accounts";
import { categoryKinds } from "@/lib/categories";

export function CreateCategoryForm() {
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
      const response = await fetch("/api/categories", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: data.get("name"), kind: data.get("kind") }),
      });
      if (response.ok) {
        form.reset();
        setMessage("Category created.");
        router.refresh();
        return;
      }
      // 422 is invalid input, and 409 is a name that's already used. Both
      // name the field.
      const errors = response.status === 422 || response.status === 409 ? parseFieldErrors(await response.json()) : [];
      setFieldErrors(errors);
      setMessage(errors.length > 0 ? "Check the details and try again." : "The category couldn't be created. Try again.");
    } catch {
      setMessage("The category couldn't be created. Check that the API is running.");
    } finally {
      setPending(false);
    }
  }

  const errorFor = (field: string) => fieldErrors.find((e) => e.field === field)?.reason;
  const nameError = errorFor("name");
  const kindError = errorFor("kind");

  return (
    <form onSubmit={onSubmit} className="form" noValidate>
      <div className="field">
        <label htmlFor="category-name">Name</label>
        <input
          id="category-name"
          name="name"
          required
          maxLength={50}
          autoComplete="off"
          aria-invalid={nameError ? true : undefined}
          aria-describedby={nameError ? "category-name-error" : undefined}
        />
        {nameError && (
          <p id="category-name-error" className="field-error">
            {nameError}
          </p>
        )}
      </div>

      <div className="field">
        <label htmlFor="category-kind">Kind</label>
        <select
          id="category-kind"
          name="kind"
          defaultValue="spending"
          aria-invalid={kindError ? true : undefined}
          aria-describedby={kindError ? "category-kind-error" : undefined}
        >
          {Object.entries(categoryKinds).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
        {kindError && (
          <p id="category-kind-error" className="field-error">
            {kindError}
          </p>
        )}
      </div>

      <button type="submit" disabled={pending}>
        {pending ? "Creating…" : "Create category"}
      </button>
      <p role="status" className="form-message">
        {message}
      </p>
    </form>
  );
}
