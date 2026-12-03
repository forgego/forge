import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import LoginPage from "./LoginPage";

const loginMock = vi.hoisted(() => vi.fn());
const navigateMock = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigateMock,
}));

vi.mock("../api/client", () => ({
  adminAPI: {
    login: (...args: any[]) => loginMock(...args),
  },
}));

describe("LoginPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
  });

  it("renders accessible form without forgot password link and calls login API on submit", async () => {
    loginMock.mockResolvedValueOnce({ token: "tok-123" });

    render(<LoginPage />);

    expect(screen.getByText("Gosaz Admin")).toBeInTheDocument();
    expect(
      screen.queryByText(/forgot password/i)
    ).not.toBeInTheDocument();

    const usernameInput = screen.getByLabelText("Username");
    const passwordInput = screen.getByLabelText("Password");

    fireEvent.change(usernameInput, { target: { value: "staff_user" } });
    fireEvent.change(passwordInput, { target: { value: "s3cret" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

    await waitFor(() => {
      expect(loginMock).toHaveBeenCalledWith({
        username: "staff_user",
        password: "s3cret",
      });
    });

    await waitFor(() => {
      expect(localStorage.getItem("admin_token")).toBe("tok-123");
      expect(navigateMock).toHaveBeenCalledWith({ to: "/" });
    });
  });

  it("shows API error in role=alert when login fails and supports password visibility toggle", async () => {
    loginMock.mockRejectedValueOnce({
      response: {
        status: 401,
        data: { error: { message: "Invalid credentials" } },
      },
    });

    render(<LoginPage />);

    const passwordInput = screen.getByLabelText("Password") as HTMLInputElement;
    expect(passwordInput.type).toBe("password");
    fireEvent.click(screen.getByRole("button", { name: "Show password" }));
    expect(passwordInput.type).toBe("text");

    fireEvent.change(screen.getByLabelText("Username"), {
      target: { value: "admin" },
    });
    fireEvent.change(passwordInput, { target: { value: "wrong" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Invalid credentials");
  });
});
