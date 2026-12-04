import { redirect } from "next/navigation";

// Accounts are the only page for now. The dashboard replaces this in slice 5.
export default function Home() {
  redirect("/accounts");
}
