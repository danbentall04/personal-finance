import type { Metadata } from "next";
import { Suspense } from "react";

import { getCategories } from "@/lib/api-server";
import { categoryKinds, groupByKind, type CategoryKind } from "@/lib/categories";

import { CreateCategoryForm } from "./create-category-form";

export const metadata: Metadata = { title: "Categories" };

// The list loads from the API on every request, so it's inside <Suspense>.
export default function CategoriesPage() {
  return (
    <main>
      <h1>Categories</h1>
      <p className="muted">
        Savings categories are for money moved to savings that isn&apos;t imported. It isn&apos;t counted as
        spending.
      </p>

      <section aria-labelledby="categories-list-heading">
        <h2 id="categories-list-heading">Your categories</h2>
        <Suspense fallback={<p className="muted">Loading categories…</p>}>
          <CategoryList />
        </Suspense>
      </section>

      <section aria-labelledby="categories-create-heading">
        <h2 id="categories-create-heading">Add a category</h2>
        <CreateCategoryForm />
      </section>
    </main>
  );
}

async function CategoryList() {
  const result = await getCategories();

  if (!result.ok) {
    return (
      <p role="alert" className="error">
        Categories couldn&apos;t be loaded. Check that the API is running, then refresh the page.
      </p>
    );
  }
  const groups = groupByKind(result.data);
  return (
    <table>
      <thead>
        <tr>
          <th scope="col">Kind</th>
          <th scope="col">Categories</th>
        </tr>
      </thead>
      <tbody>
        {(Object.keys(categoryKinds) as CategoryKind[]).map((kind) => (
          <tr key={kind}>
            <th scope="row">{categoryKinds[kind]}</th>
            <td>
              {groups[kind].length === 0 ? (
                <span className="muted">None</span>
              ) : (
                <ul className="inline-list">
                  {groups[kind].map((category) => (
                    <li key={category.id}>{category.name}</li>
                  ))}
                </ul>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
